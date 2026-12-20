// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"net/http"
	"ps4server/internal/accounts"
	"ps4server/internal/config"
	"strings"
	"unicode/utf8"
)

func (a *App) primaryUserLocked() accounts.Account {
	admin := a.cfg.Admin
	name := admin.Name
	if name == "" {
		name = admin.Username
	}
	return accounts.Account{Username: admin.Username, Name: name, Role: accounts.Admin, Hash: admin.Hash, Primary: true}
}

func (a *App) findUserLocked(username string) (accounts.Account, bool, error) {
	if username != "" && username == a.cfg.Admin.Username {
		return a.primaryUserLocked(), true, nil
	}
	return a.users.Find(username)
}

func (a *App) manageUsers(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost, http.MethodPut, http.MethodDelete:
		if !decode(w, r, &input) {
			return
		}
	default:
		fail(w, 405, "unsupported user management method")
		return
	}

	var hash string
	if input.Password != "" || r.Method == http.MethodPost {
		var err error
		hash, err = config.Hash(input.Password)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	actor, ok := a.authLocked(r)
	if !ok || actor.Setup || actor.User.Role != accounts.Admin {
		fail(w, 403, "administrator access required")
		return
	}
	if r.Method == http.MethodGet {
		users, err := a.users.List()
		if err != nil {
			fail(w, 500, "could not read user accounts")
			return
		}
		jsonOut(w, 200, append([]accounts.Account{a.primaryUserLocked()}, users...))
		return
	}

	username := strings.TrimSpace(input.Username)
	current, exists, err := a.findUserLocked(username)
	if err != nil {
		fail(w, 500, "could not read user accounts")
		return
	}
	if r.Method == http.MethodPost && exists {
		fail(w, 409, "username already exists")
		return
	}
	if r.Method != http.MethodPost && !exists {
		fail(w, 404, "user not found")
		return
	}
	if r.Method == http.MethodDelete {
		if current.Primary {
			fail(w, 403, "the primary administrator cannot be deleted")
			return
		}
		if err := a.users.Delete(username); err != nil {
			fail(w, 500, "could not save user account")
			return
		}
		a.updateUserSessionsLocked(current, true)
		jsonOut(w, 200, map[string]bool{"login_required": actor.User.Username == username})
		return
	}
	if !current.Primary && !config.SafeName.MatchString(username) {
		fail(w, 400, "use letters, numbers, underscores or hyphens for the username")
		return
	}
	if input.Role != accounts.Admin && input.Role != accounts.User {
		fail(w, 400, "invalid user role")
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = username
	}
	if utf8.RuneCountInString(name) > 80 {
		fail(w, 400, "display name must be at most 80 characters")
		return
	}
	next := accounts.Account{Username: username, Name: name, Role: input.Role, Hash: current.Hash, Primary: current.Primary}
	if hash != "" {
		next.Hash = hash
	}
	switch {
	case current.Primary:
		if next.Role != accounts.Admin {
			fail(w, 403, "the primary administrator role is fixed")
			return
		}
		err = a.savePrimaryUserLocked(next)
	case exists:
		err = a.users.Update(next)
	default:
		err = a.users.Create(next)
	}
	if err != nil {
		fail(w, 500, "could not save user account")
		return
	}
	revoke := exists && (current.Role != next.Role || current.Hash != next.Hash)
	a.updateUserSessionsLocked(next, revoke)
	jsonOut(w, 200, map[string]any{"user": next, "login_required": revoke && actor.User.Username == username})
}

func (a *App) savePrimaryUserLocked(user accounts.Account) error {
	c := a.cfg
	c.Admin.Name = user.Name
	c.Admin.Hash = user.Hash
	if err := config.Save(a.path, c); err != nil {
		return err
	}
	a.cfg = c
	return nil
}

func (a *App) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
	}
	if !decode(w, r, &input) {
		return
	}
	newPassword := config.Token()[:20]
	hash, err := config.Hash(newPassword)
	if err != nil {
		fail(w, 500, "could not generate a new password")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	actor, ok := a.authLocked(r)
	if !ok || actor.Setup || actor.User.Role != accounts.Admin {
		fail(w, 403, "administrator access required")
		return
	}
	if input.Username == actor.User.Username {
		fail(w, 400, "use Change password for your own account")
		return
	}
	user, found, err := a.findUserLocked(input.Username)
	if err != nil {
		fail(w, 500, "could not read user accounts")
		return
	}
	if !found {
		fail(w, 404, "user not found")
		return
	}
	user.Hash = hash
	if err := a.saveUserLocked(user); err != nil {
		fail(w, 500, "could not save user account")
		return
	}
	a.updateUserSessionsLocked(user, true)
	jsonOut(w, 200, map[string]string{"new_password": newPassword})
}

func (a *App) saveUserLocked(user accounts.Account) error {
	if user.Primary {
		return a.savePrimaryUserLocked(user)
	}
	return a.users.Update(user)
}

func (a *App) changePassword(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if !decode(w, r, &input) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.authLocked(r)
	if !ok || s.Setup {
		fail(w, 401, "login required")
		return
	}
	user, found, err := a.findUserLocked(s.User.Username)
	if err != nil {
		fail(w, 500, "could not read user accounts")
		return
	}
	if !found || !config.Verify(user.Hash, input.Current) {
		fail(w, 400, "current password is incorrect")
		return
	}
	user.Hash, err = config.Hash(input.New)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if err := a.saveUserLocked(user); err != nil {
		fail(w, 500, "could not save user account")
		return
	}
	a.updateUserSessionsLocked(user, true)
	next := a.newSessionLocked(w, r, false, user)
	jsonOut(w, 200, map[string]any{"csrf": next.CSRF, "user": next.User})
}

func (a *App) updateUserSessionsLocked(user accounts.Account, revoke bool) {
	user.Hash = ""
	for id, s := range a.sessions {
		if s.User.Username != user.Username {
			continue
		}
		if revoke {
			delete(a.sessions, id)
		} else {
			s.User = user
			a.sessions[id] = s
		}
	}
}
