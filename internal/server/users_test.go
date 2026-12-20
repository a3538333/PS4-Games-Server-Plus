// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/testpkg"
	"strings"
	"testing"
)

func TestUserRolesPasswordsAndDownloads(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	root := filepath.Join(dir, "packages")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "example.pkg"), testpkg.Build(nil), 0600); err != nil {
		t.Fatal(err)
	}
	c := config.Defaults()
	c.DataDir = filepath.Join(dir, "data")
	c.PublicURL = "http://nas:8080"
	c.Configured = true
	c.Mappings = []config.Mapping{{ID: "games", Category: "games", Path: root, Enabled: true}}
	c.Admin.Username = "admin"
	if err := c.Admin.SetInitialPassword(config.DefaultAdminPassword); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := config.Save(path, c); err != nil {
		t.Fatal(err)
	}
	a, err := New(ctx, path, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	if err := a.Engine().Run(ctx, c, false); err != nil {
		t.Fatal(err)
	}
	h := a.Handler(false)
	expect := func(w *httptest.ResponseRecorder, code int) {
		t.Helper()
		if w.Code != code {
			t.Fatalf("got HTTP %d, want %d: %s", w.Code, code, w.Body.String())
		}
	}
	login := func(username, password string) *httptest.ResponseRecorder {
		return request(t, h, "POST", "/api/v1/auth/login", map[string]string{"username": username, "password": password}, nil, "")
	}
	initial, initialCSRF := authInfo(t, login("admin", config.DefaultAdminPassword))
	expect(request(t, h, "GET", "/api/v1/users", nil, initial, ""), 200)
	admin, adminCSRF := authInfo(t, request(t, h, "PUT", "/api/v1/auth/password", map[string]string{
		"current_password": config.DefaultAdminPassword, "new_password": "replacement admin password",
	}, initial, initialCSRF))
	expect(request(t, h, "GET", "/api/v1/auth/session", nil, initial, ""), 401)
	expect(login("admin", config.DefaultAdminPassword), 401)
	user := map[string]string{"username": "player", "name": "玩家", "role": "user", "password": "initial player password"}
	expect(request(t, h, "POST", "/api/v1/users", user, admin, ""), 403)
	expect(request(t, h, "POST", "/api/v1/users", user, admin, adminCSRF), 200)
	expect(request(t, h, "POST", "/api/v1/users", user, admin, adminCSRF), 409)
	player, playerCSRF := authInfo(t, login("player", user["password"]))
	for _, route := range []string{"settings", "directories", "users", "logs"} {
		expect(request(t, h, "GET", "/api/v1/"+route, nil, player, ""), 403)
	}
	expect(request(t, h, "PUT", "/api/v1/users", user, player, playerCSRF), 403)
	expect(request(t, h, "GET", "/admin", nil, player, ""), http.StatusSeeOther)
	sessionBody := request(t, h, "GET", "/api/v1/auth/session", nil, player, "").Body.String()
	if !strings.Contains(sessionBody, `"name":"玩家"`) || strings.Contains(sessionBody, "config") || strings.Contains(sessionBody, "password_hash") {
		t.Fatalf("unexpected ordinary-user session: %s", sessionBody)
	}
	const detailsPath = "?path=%2Fpkg%2Fgames%2Fexample.pkg"
	public := request(t, h, "GET", "/api/v1/package"+detailsPath, nil, nil, "")
	expect(public, 200)
	if strings.Contains(public.Body.String(), `"icon"`) {
		t.Fatal("technical package metadata leaked in public details")
	}
	technical := "/api/v1/package/metadata" + detailsPath
	expect(request(t, h, "GET", technical, nil, nil, ""), 401)
	expect(request(t, h, "GET", technical, nil, player, ""), 403)
	expect(request(t, h, "GET", technical, nil, admin, ""), 200)
	const browserPath = "/download/games/example.pkg"
	expect(request(t, h, "GET", browserPath, nil, nil, ""), http.StatusSeeOther)
	expect(request(t, h, "GET", "/pkg/games/example.pkg", nil, nil, ""), http.StatusOK)
	r := httptest.NewRequest("GET", browserPath, nil)
	r.AddCookie(player)
	r.Header.Set("Range", "bytes=0-7")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	expect(w, http.StatusPartialContent)
	if w.Body.Len() != 8 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("invalid browser attachment: %v (%d bytes)", w.Header(), w.Body.Len())
	}
	resetInput := map[string]string{"username": "player"}
	expect(request(t, h, "POST", "/api/v1/users/reset-password", resetInput, player, playerCSRF), 403)
	expect(request(t, h, "POST", "/api/v1/users/reset-password", resetInput, admin, ""), 403)
	expect(request(t, h, "POST", "/api/v1/users/reset-password", map[string]string{"username": "admin"}, admin, adminCSRF), 400)
	reset := request(t, h, "POST", "/api/v1/users/reset-password", resetInput, admin, adminCSRF)
	expect(reset, 200)
	var result map[string]string
	if err := json.Unmarshal(reset.Body.Bytes(), &result); err != nil || len(result["new_password"]) < 12 {
		t.Fatal("reset did not return a generated password")
	}
	expect(request(t, h, "GET", "/api/v1/auth/session", nil, player, ""), 401)
	expect(login("player", user["password"]), 401)
	player, playerCSRF = authInfo(t, login("player", result["new_password"]))
	expect(request(t, h, "HEAD", browserPath, nil, player, ""), 200)
	authInfo(t, request(t, h, "PUT", "/api/v1/auth/password", map[string]string{
		"current_password": result["new_password"], "new_password": "changed player password",
	}, player, playerCSRF))
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load(path, false)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := New(ctx, path, saved)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reopened.Close() })
	h = reopened.Handler(false)
	authInfo(t, login("player", "changed player password"))
	admin, adminCSRF = authInfo(t, login("admin", "replacement admin password"))
	expect(request(t, h, "DELETE", "/api/v1/users", map[string]string{"username": "admin"}, admin, adminCSRF), 403)
	expect(request(t, h, "DELETE", "/api/v1/users", map[string]string{"username": "player"}, admin, adminCSRF), 200)
	expect(login("player", "changed player password"), 401)
}
