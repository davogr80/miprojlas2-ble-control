import hashlib, json, os, re, shutil, subprocess as sp, time, pathlib, yaml, serial, sys, zipfile, tempfile
P=pathlib.Path; os.umask(0o077); home=P.home();root=P(__file__).resolve().parent;os.chdir(root)
def ha(cmd):return sp.check_output(['ssh','-o','BatchMode=yes','-o','IdentitiesOnly=yes','-i',str(home/'.ssh/id_ed25519_ha'),'root@192.168.1.185',cmd],timeout=30).decode()
def sha(data): return hashlib.sha256(data).hexdigest()
b=home/'.hermes/backups/home-assistant'/time.strftime('MiProjLAS2-%Y%m%d-%H%M%S'); b.mkdir(parents=True);print(b,flush=True)
for d in ['ha','mac','firmware/src','firmware/build','flipper']:(b/d).mkdir(parents=True)
def save(name,s):
 assert not re.search(r'(?i)bearer [a-z0-9._-]{8}|(?:password|access_token|api_key|token)\s*["\x27]?:\s*\S+',s),name
 (b/name).write_text(s)
def dump(n,o):save('ha/'+n+'.yaml',yaml.safe_dump(o,allow_unicode=True,sort_keys=False))
card=json.loads(ha('''jq -c '.data.config.views[]|select(.path=="mandos-ir")|.sections[]|select(.cards[1].content=="MiProjLAS2 · HOGP BLE + ADB")' /config/.storage/lovelace.lovelace'''))
buttons=card['cards'][2]['cards'];assert len(buttons)==12
keys=[]
for btn in buttons:
 a=btn['tap_action'];assert a['target']['entity_id']=='script.proyector_mando' and a['perform_action']=='script.turn_on'; keys.append(a['data']['variables']['boton'])
dump('seccion-mandos-ir',card)
scripts=yaml.safe_load(ha('''awk '/^[^[:space:]]/{out=($0~/^proyector_/)} out' /config/scripts.yaml'''))
assert scripts['proyector_encender_ble']==json.loads(P('usb.json').read_text());m=json.dumps(scripts['proyector_mando']);print('buttons',len(keys),'scripts',len(scripts),'missing literal',[k for k in keys if k not in m]);assert all(k in m for k in ['script.proyector_apagar','script.proyector_encender_ble','rest_command.hogpd_key','androidtv.adb_command']);dump('scripts-proyector',scripts)
rest=yaml.safe_load(ha('''awk '/^  [A-Za-z_]+:|^[^[:space:]]/{out=($0~/^  hogpd_/)} out' /config/configuration.yaml'''));assert len(rest)==4;dump('rest-command',{'rest_command':rest})
opt=json.loads(ha('''ha apps info a8434a44_hogpd --raw-json | jq '.data|{slug,version,boot,options:(.options|del(.token))}' '''));assert opt['version']=='0.4.13';dump('hogpd',opt)
for f in ['board.py','bridge.py','snapshot.py','usb.json','restore.json','backend','start.sh','RECUPERACION.md']:shutil.copy2(f,b/'mac'/f)
shutil.copy2(home/'Library/LaunchAgents/com.david.miproj-usb.plist',b/'mac');save('mac/requirements.txt',sp.check_output(['uv','pip','freeze','--python',sys.executable],text=True))
for f in ['platformio.ini','src/main.cpp']:shutil.copy2('firmware/'+f,b/'firmware'/f)
for f in ['bootloader.bin','partitions.bin','firmware.bin']:shutil.copy2('firmware/.pio/build/xiao/'+f,b/'firmware/build'/f)
with serial.Serial('/dev/cu.usbmodemflip_Rickutou1',115200,timeout=.5,exclusive=True) as s:
 time.sleep(.65);s.reset_input_buffer();s.write(b'storage read /ext/apps/Scripts/beacon_xiaomi_controlado.js\r');time.sleep(.6);js=s.read(3000).split(b'Size: 409\r\n')[-1][:409];assert sha(js) in P('bridge.py').read_text();(b/'flipper/beacon_xiaomi_controlado.js').write_bytes(js)
repo=home/'Projects/xiaomi-projector-ble-ha';sp.run(['git','-C',str(repo),'archive','--format=tar.gz','-o',str(b/'hogpd-source.tar.gz'),'84dded4171a61575fcc5bb6417ef9fce302bf138'],check=True)
files=sorted(p for p in b.rglob('*') if p.is_file());save('SHA256SUMS',''.join(f'{sha(p.read_bytes())}  {p.relative_to(b)}\n' for p in files));z=shutil.make_archive(str(b),'zip',b)
with tempfile.TemporaryDirectory(dir=b.parent) as tmp:
 with zipfile.ZipFile(z) as ar:assert ar.testzip() is None;ar.extractall(tmp)
 for p in files:assert sha(p.read_bytes())==sha((P(tmp)/p.relative_to(b)).read_bytes())
 assert yaml.safe_load((P(tmp)/'ha/seccion-mandos-ir.yaml').read_text())==card
 assert yaml.safe_load((P(tmp)/'ha/scripts-proyector.yaml').read_text())==scripts
print('Verified',len(files),'files',z,sha(P(z).read_bytes()))
