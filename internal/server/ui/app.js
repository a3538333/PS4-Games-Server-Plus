// SPDX-License-Identifier: GPL-2.0-only
'use strict';
const content=document.querySelector('#content'),heading=document.querySelector('#heading'),message=document.querySelector('#message');let csrf='';let feedURLs={};let savedIGDBSecret=false;
const defaultAdminUsername='admin';
const defaultAdminPassword='admin123';
const el=(tag,text,cls)=>{const n=document.createElement(tag);if(text!==undefined)n.textContent=String(text);if(cls)n.className=cls;return n};
const pageTitle=document.querySelector('#page-title');
if(['/', '/library'].includes(location.pathname))document.querySelector('.brand').setAttribute('aria-current','page');
function notify(text,error=false){
 message.textContent=text;
 message.className=error?'error':'success';
}
let pendingRequests=0,requestTimer;
const requestStatus=document.querySelector('#request-status');
function requestStarted(){
 pendingRequests++;document.querySelector('main').setAttribute('aria-busy','true');
 if(pendingRequests===1)requestTimer=setTimeout(()=>{requestStatus.hidden=false},150);
}
function requestFinished(){
 pendingRequests=Math.max(0,pendingRequests-1);
 if(!pendingRequests){clearTimeout(requestTimer);requestStatus.hidden=true;document.querySelector('main').setAttribute('aria-busy','false')}
}

function backendMessage(message){
 if(typeof message!=='string')return message;
 const folder=message.match(/^Cannot read folder (.+) \(([^)]+)\)\. Choose an existing readable server folder;/);
 if(folder)return t('Cannot read folder {path} ({id}). Choose an existing readable server folder; Docker paths must be mounted in Compose.',{path:folder[1],id:folder[2]});
 const writable=message.match(/^Cannot write to data folder (.+)\. Choose writable storage/);
 if(writable)return t('Cannot write to data folder {path}. Choose writable storage and check the container UID/GID permissions.',{path:writable[1]});
 const directory=message.match(/^Cannot open (.+)\. Check that the folder exists/);
 if(directory)return t('Cannot open {path}. Check that the folder exists and the server can read it. In Docker, select a mounted container folder such as /packages.',{path:directory[1]});
 return t(message);
}
async function api(path,method='GET',body,quiet=false){
 if(!quiet)requestStarted();
 try{
  const options={method,headers:{'X-CSRF-Token':csrf}};
  if(body!==undefined){options.headers['Content-Type']='application/json';options.body=JSON.stringify(body)}
  let r;try{r=await fetch('/api/v1/'+path,options)}catch{throw Error(t('Cannot reach the server. Check your connection and that the server is running, then try again.'))}
  let b;try{b=await r.json()}catch{throw Error(t('The server returned an unexpected response ({status}). Check the server logs or reverse proxy, then try again.',{status:r.status}))}
  if(!r.ok){const defaults={401:t('Please sign in again. Your session may have expired.'),403:t('This action could not be verified. Reload the page and try again.'),409:t('A scan is already running. Wait for it to finish or cancel it first.'),429:t('Too many sign-in attempts. Wait 15 minutes, then try again.')};const error=Error(backendMessage((['login required','CSRF token required'].includes(b.error)?defaults[r.status]:b.error)||defaults[r.status]||t('Request failed ({status}). Please try again.',{status:r.status})));error.status=r.status;throw error}
  return b;
 }finally{if(!quiet)requestFinished()}
}

let currentUser=null;
const accountMenu=document.querySelector('#account-menu');
const logout=document.querySelector('#logout');
const signIn=document.querySelector('#site-login');
const accountName=document.querySelector('#account-name');
const accountToggle=document.querySelector('#account-toggle');
const accountSettings=document.querySelector('#account-settings');
const isAdmin=()=>currentUser?.role==='admin';

function showAccount(user){
 currentUser=user||null;
 signIn.hidden=Boolean(currentUser);
 accountSettings.hidden=!isAdmin();
 accountMenu.hidden=!currentUser;
 if(accountMenu.hidden)accountMenu.open=false;
 const name=currentUser?.name||'';
 accountName.textContent=name;
 accountName.title=name;
}
async function readSession(){
 try{
  const session=await api('auth/session','GET',undefined,true);
  csrf=session.csrf;
  showAccount(session.user);
  return session;
 }catch(error){
  if(error.status!==401)throw error;
  csrf='';
  showAccount(null);
  return null;
 }
}
document.addEventListener('click',event=>{
 if(accountMenu.open&&!accountMenu.contains(event.target))accountMenu.open=false;
});
accountMenu.addEventListener('keydown',event=>{
 if(event.key==='Escape'&&accountMenu.open){
  accountMenu.open=false;
  accountToggle.focus();
 }
});

function button(text,fn,cls){
 const b=el('button',text,cls);b.type='button';
 b.addEventListener('click',async()=>{b.disabled=true;try{await fn()}catch(e){notify(e.message,true)}finally{b.disabled=false}});return b;
}
function field(parent,text,value,type='text',help=''){
 const l=el('label',text),i=el('input');i.type=type;
 if(type==='checkbox'){
  i.checked=Boolean(value);
  i.setAttribute('role','switch');
 }else i.value=value??'';
 l.append(i);if(help)l.append(el('small',help,'hint'));parent.append(l);return i;
}
function invalid(input,text){
 for(const old of input.parentElement.querySelectorAll('.field-error'))old.remove();input.setAttribute('aria-invalid','true');const hint=el('span',text,'field-error');input.parentElement.append(hint);input.focus();
 input.addEventListener('input',()=>{input.removeAttribute('aria-invalid');hint.remove();message.textContent=''},{once:true});throw Error(text);
}
function area(parent,label,value){const l=el('label',label),i=el('textarea');i.value=value;l.append(i);parent.append(l);return i}
async function copy(value,source,{
 report=notify,copiedText=t('Link copied'),
 fallbackText=t('Your browser blocked automatic copying. The link is selected; press Ctrl+C or ⌘C to copy it.'),
}={}){
 // The modern API is restricted to secure contexts; LAN HTTP needs the
 // synchronous copy-command fallback inside the user's button activation.
 if(window.isSecureContext&&navigator.clipboard?.writeText){
  try{await navigator.clipboard.writeText(value);report(copiedText);return}catch{}
 }
 const active=document.activeElement,buffer=el('textarea');buffer.value=value;buffer.readOnly=true;buffer.className='clipboard-buffer';buffer.setAttribute('aria-label',t('Clipboard buffer'));
 (document.querySelector('dialog[open]')||document.body).append(buffer);
 let copied=false;
 try{buffer.focus({preventScroll:true});buffer.select();buffer.setSelectionRange(0,value.length);copied=document.execCommand('copy')}catch{}
 finally{buffer.remove();if(active?.isConnected)active.focus({preventScroll:true})}
 if(copied){report(copiedText);return}
 // When browser policy blocks both methods, select the existing URL instead
 // of opening another modal or claiming that copying succeeded.
 const target=source||el('input');target.value=value;target.readOnly=true;
 if(!source){target.setAttribute('aria-label',t('Link to copy'));content.append(target)}
 target.focus();target.select();target.setSelectionRange(0,value.length);
 report(fallbackText);
}

function feedList(){
 const d=el('details',undefined,'feeds');
 d.append(el('summary',t('Connect PS4')),el('p',t('In PS4 Games Installer, open Settings → Servers, add a server, and paste this server address.'),'muted'));
 const keys=Object.keys(feedURLs).sort();
 const row=(label,value)=>{
  const wrapper=el('div',undefined,'feed'),input=el('input');
  input.readOnly=true;input.value=value;input.setAttribute('aria-label',label);
  wrapper.append(el('span',label),input,button(t('Copy'),()=>copy(input.value,input)));
  return wrapper;
 };
 const primary=feedURLs.games||feedURLs[keys[0]]||location.origin;
 d.append(row(t('Server address'),new URL(primary,location.origin).origin));
 if(keys.length){
  const advanced=el('details');
  advanced.append(el('summary',t('Additional and legacy client addresses')));
  for(const cat of keys)advanced.append(row(t('{category} feed URL',{category:cat}),feedURLs[cat]||location.origin+'/feeds/'+encodeURIComponent(cat)));
  d.append(advanced);
 }else d.append(el('p',t('Add a package folder in Settings to create a feed.'),'muted'));
 return d;
}
function safeURL(s){try{const u=new URL(s,location.origin);if(['http:','https:'].includes(u.protocol))return u.href}catch{}return ''}
function youtubeID(video){
 const valid=id=>typeof id==='string'&&/^[A-Za-z0-9_-]{11}$/.test(id);
 if(valid(video?.video_id))return video.video_id;
 try{const u=new URL(video?.url);if(u.protocol!=='https:'&&u.protocol!=='http:')return '';if(u.username||u.password||u.port)return '';let id='';
  if(u.hostname==='youtu.be')id=u.pathname.slice(1);
  else if(['youtube.com','www.youtube.com','m.youtube.com','www.youtube-nocookie.com'].includes(u.hostname)){
   if(u.pathname==='/watch')id=u.searchParams.get('v');
   else if(/^\/(embed|shorts|live)\//.test(u.pathname))id=u.pathname.split('/')[2];
  }return valid(id)?id:'';
 }catch{return ''}
}
function appendVideos(panel,videos){
 if(!Array.isArray(videos))return;
 const section=el('section',undefined,'videos'),seen=new Set();
 for(const video of videos){const id=youtubeID(video);if(!id||seen.has(id))continue;seen.add(id);
  const item=el('figure',undefined,'video'),frame=el('iframe'),name=typeof video?.name==='string'&&video.name.trim()?video.name:t('Game video');
  frame.src='https://www.youtube-nocookie.com/embed/'+id+'?playsinline=1';frame.title=name;frame.loading='lazy';frame.width='640';frame.height='360';frame.referrerPolicy='strict-origin-when-cross-origin';frame.allow='encrypted-media; fullscreen; picture-in-picture';frame.allowFullscreen=true;
  const watch=el('a',t('Watch on YouTube'));watch.href='https://www.youtube.com/watch?v='+id;watch.target='_blank';watch.rel='noopener noreferrer';
  item.append(el('figcaption',name),frame,watch);section.append(item);
 }
 if(seen.size){section.prepend(el('h3',t('Videos')));panel.append(section)}
}
const packageCollator=new Intl.Collator(document.documentElement.lang,{numeric:true,sensitivity:'base'});
const libraryTypes=['game','update','dlc','unknown','all'];

function packagePath(game){
 return new URL(game.package_url,location.origin).pathname;
}
function packageFamily(game){
 const contentID=String(game.content_id||'').toUpperCase();
 const titleID=String(game.title_id||'').trim().toUpperCase()||contentID.match(/-([A-Z]{4}[0-9]{5})(?=_|-|$)/)?.[1];
 if(titleID)return 'title:'+titleID;
 return contentID?'content:'+contentID:'package:'+packagePath(game);
}
function unpackCatalogs(cats){
 const packages=[];
 for(const [category,catalog] of Object.entries(cats)){
  for(const [url,record] of Object.entries(catalog.DATA||{})){
   const {is_favorite,...data}=record;
   packages.push({...data,category,package_url:url});
  }
 }
 return packages;
}
function orderPackages(packages,descending=false){
 const groups=new Map();
 for(const game of packages){
  const key=packageFamily(game),id=String(game.content_id||'');
  if(!groups.has(key))groups.set(key,{key,id,games:[]});
  const group=groups.get(key);
  if(id&&(!group.id||packageCollator.compare(id,group.id)<0))group.id=id;
  group.games.push(game);
 }
 return [...groups.values()]
  .sort((a,b)=>packageCollator.compare(a.id||a.key,b.id||b.key)||packageCollator.compare(a.key,b.key))
  .flatMap(group=>group.games.sort((a,b)=>
   packageCollator.compare(a.name,b.name)*(descending?-1:1)||
   packageCollator.compare(a.content_id||'',b.content_id||'')||
   packageCollator.compare(a.version||'',b.version||'')||
   packageCollator.compare(packagePath(a),packagePath(b))
  ));
}
function libraryQuery(source){
 const query=new URLSearchParams();
 for(const key of ['q','type','sort']){
  if(source.has(key))query.set(key,source.get(key));
 }
 return query;
}
function detailsURL(game){
 const query=libraryQuery(new URLSearchParams(location.search));
 query.set('path',packagePath(game));
 return '/package?'+query;
}
function coverImage(game){
 const img=el('img');
 img.src=(game.cover_url&&safeURL(game.cover_url))||'/fallback.svg';
 img.loading='lazy';
 img.alt='';
 img.onerror=()=>{img.onerror=null;img.src='/fallback.svg'};
 return img;
}
function downloadPath(game){
 return '/download/'+packagePath(game).slice('/pkg/'.length);
}
function downloadAction(game){
 const link=el('a',currentUser?t('Download package'):t('Sign in to download'),'action-link');
 link.href=currentUser?downloadPath(game):'/login?'+new URLSearchParams({next:location.pathname+location.search});
 return link;
}

function appendPackageMetadata(panel,game){
 const metadata=game.igdb||{};
 if(metadata.summary)panel.append(el('p',metadata.summary));
 if(metadata.storyline)panel.append(el('p',metadata.storyline));
 for(const [key,label] of [
  ['genres','Genres'],['themes','Themes'],['developers','Developers'],
  ['publishers','Publishers'],['game_modes','Game modes'],
 ]){
  if(metadata[key]?.length)panel.append(el('p',t(label)+t(': ')+metadata[key].join(', ')));
 }

 const shots=el('div',undefined,'shots');
 for(const shot of metadata.media?.screenshots||[]){
  const src=safeURL(shot.url);
  if(!src)continue;
  const img=el('img');
  img.src=src;
  img.loading='lazy';
  img.alt=t('Game screenshot');
  if(Number.isSafeInteger(shot.width)&&Number.isSafeInteger(shot.height)&&shot.width>0&&shot.height>0&&shot.width<=16384&&shot.height<=16384){
   img.width=shot.width;
   img.height=shot.height;
  }
  shots.append(img);
 }
 if(shots.childElementCount)panel.append(shots);
 appendVideos(panel,metadata.videos);

 const relationships=el('section');
 for(const [key,label] of [
  ['dlcs','DLC'],['expansions','Expansions'],['standalone_expansions','Standalone expansions'],
  ['remakes','Remakes'],['remasters','Remasters'],['ports','Ports'],['expanded_games','Expanded editions'],
 ]){
  const items=metadata.relationships?.[key];
  if(Array.isArray(items)&&items.length)relationships.append(el('p',t(label)+t(': ')+items.map(i=>i.name).join(', ')));
 }
 if(relationships.childElementCount){
  relationships.prepend(el('h3',t('Related games')));
  panel.append(relationships);
 }
}

async function showPackageMetadata(path){
 if(document.querySelector('.account-dialog[open]'))return;
 const metadata=await api('package/metadata?'+new URLSearchParams({path}));
 const {dialog,form,controls}=accountDialog(t('Package metadata'));
 form.append(el('pre',JSON.stringify(metadata,null,2),'package-metadata'));
 controls.append(button(t('Close'),()=>dialog.close()));
 dialog.showModal();
}

async function packageDetails(){
 document.body.classList.add('package-page');
 const params=new URLSearchParams(location.search);
 const returnQuery=libraryQuery(params);
 const back=el('a',t('Back to library'),'library-back');
 back.href='/library'+(returnQuery.size?'?'+returnQuery:'');
 pageTitle.before(back);
 const path=params.get('path')||'';
 let details;
 try{
  details=await api('package?'+new URLSearchParams({path}));
 }catch(error){
  if(error.status!==404)throw error;
  heading.textContent=t('Package unavailable');
  content.append(el('p',t('This package is no longer in the library.'),'muted'));
  return;
 }
 const game={...details.package,package_url:details.package_url};
 heading.textContent=game.name;
 document.title=game.name+' · PS4 Games Server Plus';

 const hero=el('div',undefined,'package-hero panel'),cover=coverImage(game),summary=el('div');
 cover.className='package-cover';
 cover.loading='eager';
 const firmware=t('{version} · Firmware {firmware}',{version:game.version,firmware:game.min_fw||t('Unknown')});
 summary.append(el('p',[game.title_id||t('Homebrew'),packageType(game.package_type),firmware].join(' · ')));
 if(game.content_id)summary.append(el('p',game.content_id,'package-address'));
 const heroActions=el('div',undefined,'row package-actions');
 heroActions.append(downloadAction(game));
 if(isAdmin())heroActions.append(button(t('Package metadata'),()=>showPackageMetadata(path)),
  button(t('Copy package URL'),()=>copy(game.package_url)));
 summary.append(heroActions);
 hero.append(cover,summary);
 content.append(hero);

 const matching=Object.entries(details.related).map(([url,record])=>({...record,package_url:url}));
 const linked=el('section',undefined,'panel linked-packages');
 const groups=el('div',undefined,'package-groups');
 linked.append(el('h2',t('Related packages')),groups);
 for(const [kind,label] of [['game','Base games'],['update','Updates'],['dlc','DLC']]){
  const items=orderPackages(matching.filter(item=>item.package_type===kind));
  const section=el('section',undefined,'package-kind');
  section.append(el('h3',t(label)));
  if(!items.length)section.append(el('p',t('No matching packages in the library.'),'muted'));
  else{
   const list=el('ul',undefined,'package-list');
   for(const item of items){
    const entry=el('li'),info=el('div',undefined,'package-item-info'),title=el('a',item.name);
    title.href=detailsURL(item);
    if(packagePath(item)===packagePath(game))title.setAttribute('aria-current','page');
    info.append(title,el('small',item.version||t('Unknown')));
    entry.append(info);
    if(currentUser){
     const address=isAdmin()?item.package_url:new URL(downloadPath(item),location.origin).href;
     const actions=el('div',undefined,'row package-actions');
     actions.append(downloadAction(item),button(t('Copy package URL'),()=>copy(address)));
     entry.append(actions);
    }
    list.append(entry);
   }
   section.append(list);
  }
  groups.append(section);
 }
 content.append(linked);
 const metadata=el('section',undefined,'panel package-metadata');
 appendPackageMetadata(metadata,game);
 if(metadata.childElementCount)content.append(metadata);
}

async function library(){
 document.body.classList.add('library');
 let all=unpackCatalogs(await api('library'));
 if(isAdmin())feedURLs=await api('feeds');
 const tools=el('div',undefined,'toolbar');
 const search=el('input'),type=el('select'),sort=el('select');
 search.type='search';
 search.placeholder=t('Search games or title IDs');
 search.setAttribute('aria-label',t('Search library'));
 type.setAttribute('aria-label',t('Package type'));
 sort.setAttribute('aria-label',t('Sort within game'));
 function addOptions(select,values){
  for(const [value,text] of values){
   const option=el('option',text);option.value=value;select.append(option);
  }
 }
 addOptions(type,libraryTypes.map(value=>[value,value==='all'?t('All package types'):packageType(value)]));
 addOptions(sort,[['asc',t('Name A–Z')],['desc',t('Name Z–A')]]);
 const params=new URLSearchParams(location.search),typeFromURL=params.get('type');
 search.value=params.get('q')||'';
 type.value=libraryTypes.includes(typeFromURL)?typeFromURL:'game';
 sort.value=params.get('sort')==='desc'?'desc':'asc';
 tools.append(search,type,sort);
 const count=el('p',undefined,'result-count'),grid=el('div',undefined,'grid');
 count.setAttribute('role','status');
 const feeds=feedList();
 if(isAdmin())pageTitle.append(feeds);
 content.append(tools,count,grid);

 function updateFilters(){
  const url=new URL(location.href);
  for(const [key,value,initial] of [['q',search.value,''],['type',type.value,'game'],['sort',sort.value,'asc']]){
   if(value===initial)url.searchParams.delete(key);
   else url.searchParams.set(key,value);
  }
  history.replaceState(null,'',url);
  draw();
 }

 function draw(){
  grid.replaceChildren();
  const query=search.value.trim().toLowerCase();
  const list=orderPackages(all,sort.value==='desc').filter(game=>
   (type.value==='all'||game.package_type===type.value)&&
   [game.name,game.title_id,game.content_id].filter(Boolean).join(' ').toLowerCase().includes(query)
  );
  count.textContent=list.length===all.length?t('{count} packages',{count:list.length}):t('{count} of {total} packages',{count:list.length,total:all.length});
  for(const game of list){
   const card=el('a',undefined,'card');
   card.href=detailsURL(game);
   const text=el('div');
   text.append(el('span',packageType(game.package_type),'badge'),el('h3',game.name),
    el('small',[game.title_id||t('Homebrew'),'v'+game.version].join(' · ')));
   card.append(coverImage(game),text);
   const item=el('article',undefined,'library-item');
   item.append(card);
   if(isAdmin()){
    const exclude=button('⊘',async()=>{
     try{
      const result=await api('exclusions','PUT',{package_url:game.package_url,is_excluded:!game.is_excluded});
      game.is_excluded=result.is_excluded;
      paintExcluded();
     }catch(error){
      await readSession();feeds.hidden=!isAdmin();if(!isAdmin())draw();throw error;
     }
    },'exclude-toggle');
    function paintExcluded(){
     exclude.setAttribute('aria-pressed',String(Boolean(game.is_excluded)));
     exclude.setAttribute('aria-label',t(game.is_excluded?'Show in clients: {name}':'Exclude from clients: {name}',{name:game.name}));
     exclude.title=t(game.is_excluded?'Show in clients':'Exclude from clients (still visible here)');
    }
    paintExcluded();
    item.append(exclude);
   }
   grid.append(item);
  }
  if(!all.length){
   const empty=el('div',undefined,'empty');
   empty.append(el('h3',t('No packages published yet')));
   if(isAdmin()){
    empty.append(el('p',t('Add a package folder and start a scan in Settings.')));
    const settings=el('a',t('Open Settings'));settings.href='/admin';empty.append(settings);
   }
   grid.append(empty);
  }else if(!list.length){
   const empty=el('div',undefined,'empty');
   empty.append(el('h3',t('No matching packages')),button(t('Clear filters'),()=>{
    search.value='';type.value='all';sort.value='asc';updateFilters();search.focus();
   }));
   grid.append(empty);
  }
 }
 for(const field of [search,type,sort])field.addEventListener('input',updateFilters);
 draw();
 let refreshing=false,lastStatus;
 async function refresh(){
  if(refreshing)return;
  refreshing=true;
  try{
   const status=await api('library/status','GET',undefined,true);
   if(status.packages!==all.length||lastStatus&&(lastStatus.folder_revision!==status.folder_revision||lastStatus.revision!==status.revision)){
    const [catalog,urls]=await Promise.all([api('library','GET',undefined,true),isAdmin()?api('feeds','GET',undefined,true):Promise.resolve({})]);
    all=unpackCatalogs(catalog);
    feedURLs=urls;
    feeds.replaceChildren(...feedList().children);
    draw();
   }
   lastStatus=status;
  }catch(error){notify(error.message,true)}
  finally{refreshing=false}
 }
 await refresh();
 setInterval(refresh,2000);
}
async function login(){
 document.body.classList.add('login-page');
 const card=el('div',undefined,'login-card');
 const backdrop=el('div',undefined,'login-backdrop');
 backdrop.setAttribute('aria-hidden','true');
 document.querySelector('main').append(backdrop,card);
 card.append(pageTitle,message,content);
 heading.textContent=t('Sign in');
 if(new URLSearchParams(location.search).has('restart')){
  notify(t('Settings saved. Restart the server to apply the new listeners. You can sign in here to finish the first scan.'));
 }

 const form=el('form',undefined,'login-form');
 form.setAttribute('aria-labelledby','heading');
 const user=field(form,t('Username'),defaultAdminUsername,'text');
 const pass=field(form,t('Password'),'','password');
 user.name='username';
 user.autocomplete='username';
 user.autocapitalize='none';
 user.spellcheck=false;
 user.required=true;
 pass.name='password';
 pass.autocomplete='current-password';
 pass.required=true;

 const submit=el('button',t('Sign in'),'primary');
 submit.type='submit';
 form.append(submit);
 form.onsubmit=async e=>{
  e.preventDefault();
  submit.disabled=true;
  message.textContent='';
  try{
   const b=await api('auth/login','POST',{username:user.value,password:pass.value});
   csrf=b.csrf;
   const first=new URLSearchParams(location.search).has('first')&&b.user.role==='admin';
   if(first){
    try{await api('scan','POST',{force:false})}catch(error){if(error.status!==409)throw error}
   }
   const requested=new URLSearchParams(location.search).get('next');
   const next=requested&&requested.startsWith('/package?')?requested:'/library';
   location.href=first?'/admin#folders':next;
  }catch(error){
   notify(error.message,true);
   submit.disabled=false;
  }
 };

 const recovery=el('details',undefined,'password-help');
 recovery.append(
  el('summary',t('Forgot your password?')),
  el('p',t('Stop the server and run this command on the computer that hosts it. Use the path to your active config file.')),
  el('code',String.raw`.\ps4-server.exe password-reset -config .\config.json`),
  el('p',t('On Windows, type a new password of at least 12 characters, press Enter, then press Ctrl+Z and Enter. Start the server again.'))
 );
 content.append(form,recovery);
}
function folderTable(parent,c,managed=false){
 const info=el('div',undefined,'mapping-help');
 info.append(
  el('p',t('Each library includes the built-in folders Games, DLC and Updates. Other folders under the library can still be scanned.')),
  el('p',t('Package metadata takes precedence. If it does not identify the type, only the first subfolder can provide a fallback. With no match, the type is Unknown.')),
 );
 if(c.data_dir==='/data')info.append(el('p',t('Use /packages for the mounted games folder. Other host folders need a Compose mount.')));
 const wrap=el('div',undefined,'mapping-table-wrap');
 const table=el('table',undefined,'mapping-table');
 if(managed)table.classList.add('managed-folders');
 const head=el('thead'),headers=el('tr'),body=el('tbody');
 for(const label of ['Folder identifier','Library name','Root folder',managed?'Scan progress':'Enabled','Actions']){
  const cell=el('th',t(label));cell.scope='col';headers.append(cell);
 }
 head.append(headers);table.append(head,body);wrap.append(table);
 parent.append(info,wrap);
 return {headers,body};
}

function mappingEditor(parent,c){
 const mountedPackages=c.data_dir==='/data';
 const {headers,body}=folderTable(parent,c);
 const empty=el('tr'),emptyCell=el('td',t('No package folders yet.'),'muted');
 emptyCell.colSpan=headers.children.length;
 empty.append(emptyCell);body.append(empty);
 const rows=[];
 function add(mapping){
  if(!mapping){
   const bytes=crypto.getRandomValues(new Uint8Array(6));
   const id='folder-'+Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
   mapping={id,path:mountedPackages?'/packages':'',enabled:true};
  }
  const row=el('tr');
  const idCell=el('td');idCell.append(el('code',mapping.id));
  const nameCell=el('td'),name=el('input');
  name.value=mapping.name||'';
  name.setAttribute('aria-label',t('Library name'));
  nameCell.append(name);
  const pathCell=el('td'),path=el('input');
  path.value=mapping.path;
  path.placeholder=mountedPackages?'/packages':'C:\\PS4Packages';
  path.setAttribute('aria-label',t('Root folder'));
  pathCell.append(path);
  function updateNamePlaceholder(){
   name.placeholder=path.value.trim().split(/[\\/]/).filter(Boolean).pop()||'PS4';
  }
  path.addEventListener('input',updateNamePlaceholder);
  updateNamePlaceholder();
  const enabledCell=el('td'),enabled=el('input');
  enabled.type='checkbox';enabled.setAttribute('role','switch');enabled.checked=mapping.enabled;
  enabled.setAttribute('aria-label',t('Include this folder'));
  enabledCell.append(enabled);
  const actionCell=el('td'),actions=el('div',undefined,'row');
  const entry={mapping,name,path,enabled};
  actions.append(button(t('Browse folders'),()=>browse(path)),button(t('Remove'),()=>{
   row.remove();
   rows.splice(rows.indexOf(entry),1);
   empty.hidden=rows.length>0;
  }));
  actionCell.append(actions);
  row.append(idCell,nameCell,pathCell,enabledCell,actionCell);
  rows.push(entry);
  body.append(row);
  empty.hidden=true;
 }
 for(const mapping of c.mappings||[])add(mapping);
 const actions=el('div',undefined,'row folder-actions');
 actions.append(button(t('Add folder'),()=>add()));
 parent.append(actions);
 return()=>rows.map(({mapping,name,path,enabled})=>({
  ...mapping,name:name.value.trim(),path:path.value.trim(),enabled:enabled.checked,
 }));
}
async function browse(input){
 const dialog=el('dialog',undefined,'directory-dialog'),title=el('h2',t('Choose a server folder'));
 title.id='directory-dialog-title';
 dialog.setAttribute('aria-labelledby',title.id);
 const locationBar=el('div',undefined,'directory-location');
 const path=el('output');
 path.setAttribute('aria-label',t('Directory path'));
 const body=el('div',undefined,'browser'),error=el('p',undefined,'error');
 body.tabIndex=-1;
 error.setAttribute('role','alert');
 let current=null,drives=[],showingDrives=false,loading=false;
 const disks=button(t('Disks'),()=>{showingDrives=true;error.textContent='';render();body.focus({preventScroll:true})});
 const select=button(t('Use this folder'),()=>{input.value=current.path;input.dispatchEvent(new Event('input',{bubbles:true}));dialog.close()},'primary');
 const controls=el('div',undefined,'actions');
 controls.append(button(t('Cancel'),()=>dialog.close()),select);
 locationBar.append(disks,path);
 dialog.append(title,locationBar,error,body,controls);
 document.body.append(dialog);
 dialog.addEventListener('close',()=>dialog.remove(),{once:true});

 function render(){
  disks.hidden=!drives.length||showingDrives;
  disks.disabled=loading;
  select.disabled=loading||showingDrives||!current;
  path.textContent=showingDrives?t('Disks'):current?.path||'';
  body.replaceChildren();
  if(loading){
   const progress=el('progress');
   progress.setAttribute('aria-label',t('Loading folders'));
   body.append(progress,el('p',t('Reading folders from the server…'),'muted'));
  }else if(showingDrives){
   for(const drive of drives)body.append(button(drive,()=>load(drive)));
  }else if(current){
   if(current.parent)body.append(button(t('↑ Parent folder'),()=>load(current.parent),'directory-parent'));
   const separator=current.roots.includes('/')?'/':'\\';
   for(const child of current.directories)body.append(button(child.split(separator).pop(),()=>load(child)));
   if(!current.directories.length)body.append(el('p',t('No subfolders. You can select this folder.'),'muted'));
  }
  body.scrollTop=0;
 }
 async function load(requested){
  if(loading)return;
  loading=true;
  error.textContent='';
  render();
  try{
   current=await api('directories?path='+encodeURIComponent(requested));
   drives=current.roots.filter(root=>/^[A-Z]:\\$/i.test(root));
   showingDrives=!requested&&drives.length>0;
  }catch(e){
   error.textContent=e.message;
  }finally{
   loading=false;
   if(dialog.open){render();body.focus({preventScroll:true})}
  }
 }
 dialog.showModal();
 const requested=input.value.trim();
 await load(requested);
 if(requested&&!current&&dialog.open){
  const message=error.textContent;
  await load('');
  if(current&&dialog.open)error.textContent=message;
 }
}
function credentials(parent,c){
 const username=c.admin.username||defaultAdminUsername;
 const u=field(parent,t('Administrator username'),username);
 const p=field(parent,t('Password'),c.admin.password??(username===defaultAdminUsername?defaultAdminPassword:''),'password',t('The initial admin password is admin123. You can choose a different password now or change it later.'));
 u.autocomplete='username';p.autocomplete='new-password';
 u.addEventListener('input',()=>{if(u.value.trim()!==defaultAdminUsername&&p.value===defaultAdminPassword)p.value=''});
 return()=>{
  const username=u.value.trim();
  if(!username)invalid(u,t('Enter an administrator username.'));
  if(p.value.length<12&&!(username===defaultAdminUsername&&p.value===defaultAdminPassword))invalid(p,t('Use at least 12 characters for your password.'));
  return {username,password:p.value};
 };
}
function scanFields(parent,c){
 const start=field(parent,t('Scan when the server starts'),c.scan.startup,'checkbox',t('Recommended. Finds new packages after a restart.')),interval=field(parent,t('Check for new packages every'),c.scan.interval_minutes,'number',t('Minutes. Use 15 for automatic checks, or 0 to scan manually.'));interval.min='0';interval.step='1';
 return()=>({startup:start.checked,interval_minutes:Number(interval.value)});
}
function igdbFields(parent,c){
 parent.append(el('p',t('IGDB adds descriptions, genres and screenshots. It is optional: your packages and downloads work without it.'),'muted'));
 const enabled=field(parent,t('Fetch game details from IGDB'),c.igdb.enabled,'checkbox');
 const inputs=el('div'),id=field(inputs,t('IGDB Client ID'),c.igdb.client_id),secret=field(inputs,t('IGDB Client Secret'),'','password',t('Leave blank to keep the saved secret.'));parent.append(inputs);
 const link=el('a',t('How to get IGDB credentials'));link.href='https://api-docs.igdb.com/#account-creation';link.target='_blank';link.rel='noopener noreferrer';inputs.append(link);
 const toggle=()=>{inputs.hidden=!enabled.checked};enabled.addEventListener('change',toggle);toggle();
 return()=>{if(enabled.checked&&!id.value.trim())invalid(id,t('Enter your IGDB Client ID, or turn off game details for now.'));if(enabled.checked&&!secret.value&&!c.igdb.client_secret&&!savedIGDBSecret)invalid(secret,t('Enter your IGDB Client Secret, or skip game details for now.'));return {...c.igdb,enabled:enabled.checked,client_id:id.value.trim(),client_secret:secret.value||c.igdb.client_secret||''}};
}
async function setup(){
 heading.textContent=t('Server setup');let c;
 const token=new URLSearchParams(location.hash.slice(1)).get('token');
 if(token){const b=await api('setup/open','POST',{token});csrf=b.csrf;c=b.config;savedIGDBSecret=Boolean(b.igdb_secret_set);history.replaceState(null,'','/setup')}
 else{const b=await api('auth/session');if(!b.setup)throw Error(t('Open the full setup link from your server terminal or container logs, including #token=.'));csrf=b.csrf;c=b.config;savedIGDBSecret=Boolean(b.igdb_secret_set)}
 let step=0;const shell=el('div',undefined,'wizard'),stepsList=el('ol',undefined,'wizard-steps'),panel=el('div',undefined,'panel wizard-panel');shell.append(stepsList,panel);content.append(shell);const save={};
 const steps=[
 [t('Account'),t('Create your administrator account'),t('Protect settings with a username and password. Your PS4 downloads will not need a login.'),()=>{save.admin=credentials(panel,c)}],
 [t('Folders'),t('Choose your package folders'),t('Add a folder containing PS4 .pkg files. Subfolders are scanned automatically.'),()=>{if(!c.mappings.length)panel.append(el('p',c.data_dir==='/data'?t('In this container, start with /packages. This is the games folder mounted by Compose.'):t('Choose folders on the computer running this server.'),'muted'));save.mappings=mappingEditor(panel,c)}],
 [t('Scan schedule'),t('Keep your library current'),t('Scans read package details without copying large game files.'),()=>{save.scan=scanFields(panel,c)}],
 [t('Game details'),t('Add optional game details'),t('You can skip this and enable it later in Settings.'),()=>{save.igdb=igdbFields(panel,c)}],
 [t('Review'),t('Ready to build your library'),t('Save your settings, then sign in to start scanning. Packages appear before optional game details finish.'),()=>{
 const review=el('dl',undefined,'review');for(const [label,value]of [[t('Package folders'),c.mappings.filter(m=>m.enabled).map(m=>m.path).join(', ')||t('None yet — add a folder later')],[t('Game details'),c.igdb.enabled?t('Enabled (runs after packages appear)'):t('Skipped')]])review.append(el('dt',label),el('dd',value));panel.append(review);
 }]
 ];
 function draw(){message.textContent='';stepsList.replaceChildren();steps.forEach((entry,index)=>{const li=el('li',entry[0],index===step?'active':index<step?'done':'');if(index===step)li.setAttribute('aria-current','step');stepsList.append(li)});panel.replaceChildren(el('p',t('Step {step} of {total}',{step:step+1,total:steps.length}),'step-counter'),el('h2',steps[step][1]),el('p',steps[step][2],'step-description'));steps[step][3]();const actions=el('div',undefined,'actions');if(step>0)actions.append(button(t('Back'),()=>{collect(false);step--;draw()}));
 if(step<steps.length-1)actions.append(button(t('Continue'),async()=>{collect(true);if(step===1)for(const m of c.mappings.filter(m=>m.enabled)){try{await api('directories?path='+encodeURIComponent(m.path))}catch(e){throw Error(t('Cannot use {path}: {error}',{path:m.path,error:e.message}))}}step++;draw()},'primary'));
 else actions.append(button(t('Save and start'),async()=>{const result=await api('setup','PUT',c);location.href='/login?first=1'+(result.restart_required?'&restart=1':'')},'primary'));panel.append(actions);
 }
 function collect(validate){
 if(step===0){if(validate)c.admin=save.admin();else{const inputs=panel.querySelectorAll('input');c.admin={username:inputs[0].value,password:inputs[1].value}}}
 if(step===1){c.mappings=save.mappings();if(validate){for(const m of c.mappings){if(m.enabled&&!m.path)throw Error(t('Select a package folder, or remove the empty folder row.'))}}}
 if(step===2){c.scan=save.scan();if(validate&&(!Number.isSafeInteger(c.scan.interval_minutes)||c.scan.interval_minutes<0))throw Error(t('Enter a whole number of minutes: 15 for automatic checks, or 0 for manual scanning.'))}
 if(step===3){if(validate)c.igdb=save.igdb();else{const fields=panel.querySelectorAll('input');c.igdb={...c.igdb,enabled:fields[0].checked,client_id:fields[1].value,client_secret:fields[2].value||c.igdb.client_secret||''}}}
 }draw();
}
function accountDialog(title){
 const dialog=el('dialog',undefined,'account-dialog');
 const heading=el('h2',title);
 heading.id='account-dialog-title';
 dialog.setAttribute('aria-labelledby',heading.id);
 const form=el('form'),status=el('p',undefined,'error');
 form.id='account-dialog-form';
 status.setAttribute('role','alert');
 const controls=el('div',undefined,'actions');
 dialog.append(heading,form,controls);
 dialog.addEventListener('close',()=>dialog.remove(),{once:true});
 document.body.append(dialog);
 return {dialog,form,status,controls};
}

function confirmAction(title,message){
 const {dialog,form,controls}=accountDialog(title);
 form.append(el('p',message));
 controls.append(button(t('Cancel'),()=>dialog.close()),button(title,()=>dialog.close('confirm'),'primary'));
 return new Promise(resolve=>{
  dialog.addEventListener('close',()=>resolve(dialog.returnValue==='confirm'),{once:true});
  dialog.showModal();
 });
}

async function signOut(){
 await api('auth/logout','POST',{});
 location.href='/library';
}

function passwordDialog(){
 if(document.querySelector('.account-dialog[open]'))return;
 const {dialog,form,status,controls}=accountDialog(t('Change password'));
 const old=field(form,t('Current password'),'','password');
 const next=field(form,t('New password'),'','password',t('Use at least 12 characters for your password.'));
 const confirmPassword=field(form,t('Confirm new password'),'','password');
 old.autocomplete='current-password';
 next.autocomplete=confirmPassword.autocomplete='new-password';
 old.required=next.required=confirmPassword.required=true;
 next.minLength=12;
 controls.append(button(t('Cancel'),()=>dialog.close()));
 const submit=el('button',t('Save password'),'primary');
 submit.type='submit';
 submit.setAttribute('form',form.id);
 controls.append(submit);
 form.append(status);
 form.onsubmit=async event=>{
  event.preventDefault();
  if(next.value!==confirmPassword.value){
   status.textContent=t('The new passwords do not match.');
   confirmPassword.focus();
   return;
  }
  submit.disabled=true;
  try{
   const result=await api('auth/password','PUT',{current_password:old.value,new_password:next.value});
   csrf=result.csrf;
   showAccount(result.user);
   dialog.close();
   notify(t('Password updated.'));
  }catch(error){status.textContent=error.message}
  finally{submit.disabled=false}
 };
 dialog.showModal();
}

function userManager(section){
 const table=el('table',undefined,'users-table');
 const titles=el('tr'),thead=el('thead'),rows=el('tbody');
 for(const label of ['Display name','Username','Role','Actions']){
  const cell=el('th',t(label));cell.scope='col';titles.append(cell);
 }
 thead.append(titles);table.append(thead,rows);
 const scroller=el('div',undefined,'users-table-wrap');
 scroller.append(table);
 const header=el('div',undefined,'section-title');
 header.append(el('h2',t('User management')),button(t('Add user'),()=>edit(),'primary'));
 section.append(header,scroller);

 async function refresh(){
  const users=await api('users');
  rows.replaceChildren();
  for(const user of users){
   const row=el('tr'),name=el('td',user.name),username=el('td',user.username),role=el('td');
   const roleTag=el('span',t(user.role==='admin'?'Administrator':'User'),'role-tag');
   roleTag.dataset.role=user.role;
   role.append(roleTag);
   const cell=el('td'),actions=el('div',undefined,'row');
   const editButton=button(t('Edit'),()=>edit(user));
   editButton.setAttribute('aria-label',t('Edit {name}',{name:user.name}));
   actions.append(editButton);
   if(user.username!==currentUser.username){
    const reset=button(t('Reset password'),()=>resetPassword(user));
    reset.setAttribute('aria-label',t('Reset password for {name}',{name:user.name}));
    actions.append(reset);
   }
   if(!user.primary){
    const remove=button(t('Remove'),async()=>{
     if(!await confirmAction(t('Remove'),t('Remove the account for {name}?',{name:user.name})))return;
     const result=await api('users','DELETE',{username:user.username});
     if(result.login_required){location.href='/login';return}
     await refresh();
     notify(t('User removed.'));
    });
    remove.setAttribute('aria-label',t('Remove {name}',{name:user.name}));
    actions.append(remove);
   }
   cell.append(actions);
   row.append(name,username,role,cell);
   rows.append(row);
  }
 }
 function edit(user){
  const {dialog,form,status,controls}=accountDialog(t(user?'Edit user':'Add user'));
  const username=field(form,t('Username'),user?.username||'','text');
  const name=field(form,t('Display name'),user?.name||'','text');
  username.required=true;
  username.readOnly=Boolean(user);
  username.autocomplete='off';
  name.maxLength=80;
  const roleLabel=el('label',t('Role')),role=el('select');
  for(const [value,label] of [['user','User'],['admin','Administrator']]){
   const option=el('option',t(label));option.value=value;role.append(option);
  }
  role.value=user?.role||'user';
  role.disabled=Boolean(user?.primary);
  roleLabel.append(role);form.append(roleLabel);
  let password;
  if(!user){
   password=field(form,t('Password'),'','password',t('Use at least 12 characters for your password.'));
   password.autocomplete='new-password';
   password.minLength=12;
   password.required=true;
  }
  const submit=el('button',t(user?'Save user':'Add user'),'primary');
  submit.type='submit';
  submit.setAttribute('form',form.id);
  controls.append(button(t('Cancel'),()=>dialog.close()),submit);
  form.append(status);
  form.onsubmit=async event=>{
   event.preventDefault();
   submit.disabled=true;
   try{
    const result=await api('users',user?'PUT':'POST',{
     username:username.value.trim(),name:name.value.trim(),role:role.value,password:password?.value||'',
    });
    if(result.login_required){location.href='/login';return}
    if(result.user.username===currentUser.username)showAccount(result.user);
    dialog.close();
    await refresh();
    notify(t(user?'User saved.':'User added.'));
   }catch(error){
    if(dialog.open)status.textContent=error.message;
    else notify(error.message,true);
   }finally{submit.disabled=false}
  };
  dialog.showModal();
 }
 async function resetPassword(user){
  if(!await confirmAction(t('Reset password'),t('Reset the password for {name}? Their current password will stop working.',{name:user.name})))return;
  const result=await api('users/reset-password','POST',{username:user.username});
  const {dialog,form,status,controls}=accountDialog(t('Password reset'));
  dialog.classList.add('reset-password-dialog');
  form.append(el('p',t('Send this new password to {name}.',{name:user.name})));
  const password=field(form,t('New password'),result.new_password,'text');
  password.readOnly=true;
  password.autocomplete='off';
  password.spellcheck=false;
  status.className='copy-feedback';
  status.setAttribute('role','status');
  controls.append(button(t('Close'),()=>dialog.close()),
   button(t('Copy password'),()=>copy(password.value,password,{
    report:text=>{status.textContent=text},copiedText:t('Password copied.'),
    fallbackText:t('Automatic copying is unavailable. The password is selected; press Ctrl+C or ⌘C.'),
   }),'primary'));
  form.append(status);
  form.onsubmit=event=>event.preventDefault();
  dialog.showModal();
 }
 return refresh;
}

function managedFolders(parent,c,initialFolders,onScan){
 let mappings=initialFolders,schedule=c.scan,busy=false,jobs={};
 const selected=new Set();
 let rowScans=[];
 const toolbar=el('div',undefined,'row folder-toolbar');
 const add=button(t('Add folder'),()=>editFolder(), 'primary');
 const scheduleButton=button(t('Scheduled tasks'),editSchedule);
 const removeSelected=button(t('Remove selected folders'),()=>removeFolders(removableSelection()));
 const scanSelected=button(t('Scan selected folders'),()=>scanFolders(enabledSelection()));
 toolbar.append(scheduleButton,add,removeSelected,scanSelected);
 parent.append(toolbar,el('p',t('Turning a folder off excludes it from scheduled scans and hides its packages and downloads.'),'muted folder-availability'));

 const {headers,body}=folderTable(parent,c,true);
 const firstHeader=headers.firstElementChild,heading=el('div',undefined,'folder-id');
 const all=el('input');
 all.type='checkbox';
 all.setAttribute('aria-label',t('Select all folders'));
 heading.append(all,el('span',t('Folder identifier')));
 firstHeader.replaceChildren(heading);
 all.onchange=()=>{
  selected.clear();
  if(all.checked)for(const folder of allFolders())selected.add(folder.id);
  render();
  all.focus();
 };

 function folderName(mapping){
  return mapping.name||mapping.path.split(/[\\/]/).filter(Boolean).pop()||mapping.id;
 }
 function allFolders(){
  return mappings.flatMap(mapping=>[mapping,...mapping.builtins.map(folder=>({
   ...folder,builtIn:true,parent:mapping,
  }))]);
 }
 const canScan=folder=>folder.enabled&&folder.parent?.enabled!==false;
  const activePhases=['queued','discovering','extracting','reading','publishing','metadata'];
 const activeScan=id=>activePhases.includes(jobs[id]?.phase);
 function enabledSelection(){return allFolders().filter(folder=>canScan(folder)&&!activeScan(folder.id)&&selected.has(folder.id)).map(folder=>folder.id)}
 function removableSelection(){return mappings.filter(mapping=>selected.has(mapping.id)).map(mapping=>mapping.id)}
 function updateActions(){
  const total=allFolders().length;
  all.disabled=busy||!total;
  all.checked=total>0&&selected.size===total;
  all.indeterminate=selected.size>0&&!all.checked;
  scheduleButton.disabled=add.disabled=busy;
  removeSelected.hidden=!removableSelection().length;
  scanSelected.hidden=selected.size===0;
  removeSelected.disabled=busy;
  scanSelected.disabled=busy||!enabledSelection().length;
  for(const [scan,folder,indicator,ring,percent,state,empty] of rowScans){
   const job=jobs[folder.id];
   const active=activeScan(folder.id);
   scan.disabled=busy||active||!canScan(folder);
   const complete=job?.phase==='complete';
   indicator.hidden=!active&&!complete;
   empty.hidden=!indicator.hidden;
   empty.textContent=job?.phase==='failed'?t('Scan could not finish'):job?.phase==='cancelled'?t('Scan stopped'):'—';
   if(indicator.hidden)continue;
   const queued=job.phase==='queued';
   const extracting=job.phase==='extracting';
   const measured=complete||(!queued&&!extracting&&job.total>0);
   const value=complete?100:measured?Math.min(100,Math.floor(job.visited/job.total*100)):0;
   state.textContent=complete?t(job.issues?'Scan completed with issues':'Scan complete'):t(queued?'Queued':extracting?'Extracting archives':job.phase==='metadata'?'Checking game details':'Scanning');
   percent.textContent=measured?value+'%':'…';
   ring.classList.toggle('indeterminate',!measured);
   ring.style.setProperty('--sweep',value+'%');
   ring.setAttribute('aria-label',t('Scan progress'));
   if(measured)ring.setAttribute('aria-valuenow',value);
   else ring.removeAttribute('aria-valuenow');
  }
 }
 function render(){
  body.replaceChildren();
  rowScans=[];
  if(!mappings.length){
   const row=el('tr'),cell=el('td',t('No package folders yet.'),'muted');
   cell.colSpan=headers.children.length;
   row.append(cell);body.append(row);
  }
  for(const mapping of allFolders()){
   const name=folderName(mapping),label=mapping.builtIn?folderName(mapping.parent)+' / '+name:name;
   const row=el('tr',undefined,mapping.builtIn?'built-in-folder':undefined),idCell=el('td'),id=el('div',undefined,'folder-id');
   const check=el('input');check.type='checkbox';check.checked=selected.has(mapping.id);check.disabled=busy;
   check.setAttribute('aria-label',t('Select folder {name}',{name:label}));
   check.onchange=()=>{
    if(check.checked)selected.add(mapping.id);
    else selected.delete(mapping.id);
    updateActions();
   };
   id.append(check,el('code',mapping.id));idCell.append(id);

   const nameCell=el('td');
   if(mapping.builtIn)nameCell.textContent=name;
   else{
    const edit=button(name,()=>editFolder(mapping),'folder-name');
    edit.disabled=busy;edit.setAttribute('aria-label',t('Edit folder {name}',{name}));
    nameCell.append(edit);
   }
   const pathCell=el('td');pathCell.append(el('code',mapping.path));
   const actions=el('div',undefined,'row'),actionCell=el('td'),switchLabel=el('label',undefined,'folder-switch');
   const enabled=el('input');
   enabled.type='checkbox';enabled.setAttribute('role','switch');enabled.checked=mapping.enabled;enabled.disabled=busy;
   enabled.setAttribute('aria-label',t('Enable folder {name}',{name:label}));
   enabled.onchange=()=>{
    const stored=mapping.builtIn?mapping.parent.builtins.find(folder=>folder.id===mapping.id):mapping;
    const previous=stored.enabled;
    stored.enabled=enabled.checked;
    changeMappings('PATCH',{id:mapping.id,enabled:stored.enabled}).catch(error=>{
     stored.enabled=previous;
     render();
     notify(error.message,true);
    });
   };
   switchLabel.append(enabled,el('span',t(mapping.enabled?'On':'Off')));
   const scan=button(t('Scan folder'),()=>scanFolders([mapping.id]));
   scan.setAttribute('aria-label',t('Scan folder {name}',{name:label}));
   const indicator=el('span',undefined,'row-scan-status'),ring=el('span',undefined,'scan-ring');
   const percent=el('span'),state=el('span');
   ring.setAttribute('role','progressbar');
   ring.setAttribute('aria-valuemin','0');
   ring.setAttribute('aria-valuemax','100');
   ring.append(percent);indicator.append(ring,state);
   const progressCell=el('td',undefined,'folder-progress');
   const empty=el('span','—','muted');
   progressCell.append(indicator,empty);
   rowScans.push([scan,mapping,indicator,ring,percent,state,empty]);
   actions.append(switchLabel,scan);
   if(!mapping.builtIn){
    const remove=button(t('Remove'),()=>removeFolders([mapping.id]));
    remove.disabled=busy;remove.setAttribute('aria-label',t('Remove folder {name}',{name}));
    actions.append(remove);
   }
   actionCell.append(actions);
   row.append(idCell,nameCell,pathCell,progressCell,actionCell);
   body.append(row);
  }
  updateActions();
 }

 async function changeMappings(method,changes){
  if(busy)return;
  busy=true;
  render();
  try{
   mappings=await api('folders',method,changes);
   const remaining=new Set(allFolders().map(folder=>folder.id));
   for(const id of selected)if(!remaining.has(id))selected.delete(id);
  }finally{
   busy=false;
   render();
  }
 }
 async function scanFolders(ids){
  const requested=ids.filter(id=>!activeScan(id));
  if(!requested.length)return;
  for(const id of requested)jobs[id]={phase:'queued'};
  updateActions();
  try{
   await api('scan','POST',{folders:requested});
   notify(t('Scans queued.'));
   await onScan();
  }catch(error){
   for(const id of requested)delete jobs[id];
   updateActions();
   throw error;
  }
 }
 async function removeFolders(ids){
  if(!await confirmAction(t('Remove folders'),t('Remove {count} folders from the library? The files will stay on disk.',{count:ids.length})))return;
  await changeMappings('DELETE',{ids});
  selected.clear();
  render();
 }
 function editFolder(mapping){
  const {dialog,form,status,controls}=accountDialog(t(mapping?'Edit folder':'Add folder'));
  const name=field(form,t('Library name'),mapping?.name||'');
  const path=field(form,t('Root folder'),mapping?.path??(c.data_dir==='/data'?'/packages':''));
  path.required=true;
  form.append(button(t('Browse folders'),()=>browse(path)));
  const extract=field(form,t('Automatically extract archives during scans'),Boolean(mapping?.auto_extract),'checkbox',
   t('ZIP, RAR (including volumes) and 7z. Keep PKG and JSON, SHN, or MC4 cheat files. Remove source archives after verification. Requires a writable folder.'));
  bindFolderDialog({dialog,form,status,controls},t(mapping?'Save folder':'Add folder'),()=>changeMappings(mapping?'PATCH':'POST',{
   id:mapping?.id,name:name.value.trim(),path:path.value.trim(),auto_extract:extract.checked,
  }));
 }
 function editSchedule(){
  const panel=accountDialog(t('Scheduled tasks'));
  const read=scanFields(panel.form,{scan:schedule});
  bindFolderDialog(panel,t('Save scan settings'),async()=>{
   schedule=await api('scan/schedule','PUT',read());
   notify(t('Scan settings saved.'));
  });
 }
 function setJobs(value){
  jobs=value||{};
  updateActions();
 }
 render();
 return {setJobs};
}

function bindFolderDialog({dialog,form,status,controls},label,save){
 const submit=el('button',label,'primary');
 submit.type='submit';
 submit.setAttribute('form',form.id);
 form.append(status);
 controls.append(button(t('Cancel'),()=>dialog.close()),submit);
 form.onsubmit=async event=>{
  event.preventDefault();
  submit.disabled=true;
  try{await save();dialog.close()}
  catch(error){status.textContent=error.message}
  finally{submit.disabled=false}
 };
 dialog.showModal();
}


async function admin(session){
 heading.textContent=t('Settings');
 savedIGDBSecret=Boolean(session.igdb_secret_set);
 const [c,overridesData,initialFolders]=await Promise.all([api('settings'),api('metadata/overrides'),api('folders')]);
 const tabLabels=[
  ['users','User management'],['folders','Package folders'],
  ['metadata','Game details'],['logs','Scan logs'],
 ];
 const layout=el('div',undefined,'admin-layout'),tabs=el('nav',undefined,'admin-tabs');
 tabs.setAttribute('aria-label',t('Settings sections'));
 const panes=el('div',undefined,'admin-panes'),sections={},links={};
 for(const [id,label] of tabLabels){
  const link=el('a',t(label));
  link.href='#'+id;
  links[id]=link;
  tabs.append(link);
  const section=el('section');
  sections[id]=section;
  panes.append(section);
 }
 layout.append(tabs,panes);
 content.append(layout);

 const users=el('div',undefined,'panel');
 const refreshUsers=userManager(users);
 sections.users.append(users);

 async function saveSettings(changes){
  const received=await api('settings');
  delete received.admin;
  await api('settings','PUT',{...received,...changes});
  notify(t('Saved. Folder and scan changes apply to the next scan.'));
 }

 const folders=el('div',undefined,'panel');
 folders.append(el('h2',t('Package folders')));
 const folderActions=managedFolders(folders,c,initialFolders,refresh);
 sections.folders.append(folders);

 const metadata=el('div',undefined,'panel');
 metadata.append(el('h2',t('Optional game details')));
 const getIGDB=igdbFields(metadata,c);
 metadata.append(button(t('Save game details settings'),async()=>{
  const igdb=getIGDB();
  await saveSettings({igdb});
  if(igdb.client_secret)savedIGDBSecret=true;
 },'primary section-save'));
 const overrides=el('details',undefined,'panel');
 overrides.append(el('summary',t('Advanced: metadata overrides')),
  el('p',t('This JSON object uses Title IDs as keys. Example: {"CUSA12345":{"summary":"My description"}}. Run a scan after saving.'),'muted'));
 const text=area(overrides,t('Overrides JSON'),JSON.stringify(overridesData,null,2));
 overrides.append(button(t('Save overrides'),async()=>{
  let parsed;
  try{parsed=JSON.parse(text.value)}catch{throw Error(t('Overrides must be valid JSON. Check commas, quotes and braces.'))}
  const result=await api('metadata/overrides','PUT',parsed);
  notify(t(result.status));
 }));
 sections.metadata.append(metadata,overrides);

 const logPanel=el('div',undefined,'panel'),logs=el('pre',undefined,'server-log');
 const logHeader=el('div',undefined,'section-title');
 const stop=button(t('Stop scans'),async()=>{await api('scan/cancel','POST',{});await refresh()});
 stop.hidden=true;
 logHeader.append(el('h2',t('Scan logs')),stop);
 logs.setAttribute('role','log');
 logs.setAttribute('aria-label',t('Scan logs'));
 logs.setAttribute('aria-live','off');
 logs.tabIndex=0;
 logPanel.append(logHeader,logs);
 const failurePanel=el('div',undefined,'panel');
 const failureTable=el('table',undefined,'users-table'),failureHead=el('thead'),failureTitles=el('tr'),failureRows=el('tbody');
 for(const label of ['File path','Failure reason','Failed attempts','Last failure']){
  const th=el('th',t(label));th.scope='col';failureTitles.append(th);
 }
 failureHead.append(failureTitles);
 failureTable.append(failureHead,failureRows);
 const failureWrap=el('div',undefined,'users-table-wrap'),noFailures=el('p',t('No failed packages.'),'muted');
 failureWrap.append(failureTable);
 failurePanel.append(el('h2',t('Failed packages')),noFailures,failureWrap);
 sections.logs.append(failurePanel,logPanel);
 const timeFormat=new Intl.DateTimeFormat(document.documentElement.lang,{dateStyle:'medium',timeStyle:'short'});

 let active='',refreshing=false;
 function showSection(){
  const hash=location.hash.slice(1);
  active=hash==='scan'?'logs':Object.hasOwn(sections,hash)?hash:'users';
  for(const id of Object.keys(sections)){
   sections[id].hidden=id!==active;
   if(id===active)links[id].setAttribute('aria-current','location');
   else links[id].removeAttribute('aria-current');
  }
  if(active==='users')refreshUsers().catch(error=>notify(error.message,true));
  else refresh();
 }
 async function refresh(){
  if(refreshing||!['folders','logs'].includes(active))return;
  refreshing=true;
  try{
   const state=await api('status','GET',undefined,true);
   folderActions.setJobs(state.folder_scans);
   stop.hidden=!state.scan.running&&!Object.values(state.folder_scans||{}).some(job=>job.phase==='queued');
   if(active!=='logs')return;
   const [lines,failures]=await Promise.all([api('logs','GET',undefined,true),api('scan/failures','GET',undefined,true)]);
   const value=lines.join('\n')||t('No server messages yet.');
   if(logs.textContent!==value){
    const follow=logs.scrollHeight-logs.scrollTop-logs.clientHeight<30;
    logs.textContent=value;
    if(follow)logs.scrollTop=logs.scrollHeight;
   }
   failureWrap.hidden=!failures.length;
   noFailures.hidden=Boolean(failures.length);
   failureRows.replaceChildren();
   for(const failed of failures){
    const row=el('tr'),path=el('td');
    path.append(el('code',failed.path));
    row.append(path,el('td',failed.reason),el('td',failed.attempts),el('td',timeFormat.format(new Date(failed.last))));
    failureRows.append(row);
   }
  }catch(error){notify(error.message,true)}
  finally{refreshing=false}
 }
 addEventListener('hashchange',showSection);
 showSection();
 setInterval(refresh,2000);
}
logout.onclick=()=>{accountMenu.open=false;signOut().catch(error=>notify(error.message,true))};
document.querySelector('#change-password').onclick=()=>{accountMenu.open=false;passwordDialog()};
const pageLoading=el('div',undefined,'page-loading'),pageLoadingBar=el('progress');
pageLoadingBar.setAttribute('aria-label',t('Loading page data'));
pageLoading.append(pageLoadingBar,el('p',t('Loading data from your server…')),el('small',t('This may take a moment on a NAS. The page will update when it is ready.')));
content.append(pageLoading);
(async()=>{
 try{
  if(location.pathname==='/setup'){await setup();return}
  const session=await readSession();
  if(location.pathname==='/login')await login();
  else if(location.pathname==='/package')await packageDetails();
  else if(location.pathname==='/admin'){
   if(!session?.user){location.href='/login';return}
   await admin(session);
  }else await library();
 }catch(error){notify(error.message,true)}
 finally{pageLoading.remove()}
})();
