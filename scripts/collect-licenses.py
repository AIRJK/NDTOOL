"""Refresh notices for pinned runtime modules. Maintainer utility, not an app dependency."""
from pathlib import Path
import json
import subprocess
import shutil
import hashlib

root = Path(__file__).resolve().parents[1]
dest = root / 'licenses' / 'dependencies'
dest.mkdir(parents=True, exist_ok=True)
raw = subprocess.check_output(['go', 'list', '-m', '-json', 'all'], cwd=root, text=True)
decoder = json.JSONDecoder()
modules = []
while raw.strip():
    raw = raw.lstrip()
    item, end = decoder.raw_decode(raw)
    raw = raw[end:]
    if item.get('Main'):
        continue
    directory = item.get('Replace', item).get('Dir')
    if not directory:
        continue
    source = Path(directory)
    licenses = [p for p in source.iterdir() if p.is_file() and p.name.lower().startswith(('license', 'copying', 'notice', 'copyright'))]
    label = item['Path'].replace('/', '_') + '@' + item.get('Version', 'local')
    for p in licenses:
        shutil.copy2(p, dest / (label + '-' + p.name))
    modules.append({'module': item['Path'], 'version': item.get('Version'), 'licenses': [p.name for p in licenses]})
for package in ['vue', '@vue/shared', '@vue/reactivity', '@vue/runtime-core', '@vue/runtime-dom', '@wailsio/runtime']:
    source = root / 'frontend' / 'node_modules' / package
    manifest = json.loads((source / 'package.json').read_text(encoding='utf-8'))
    paths = [p for p in source.iterdir() if p.is_file() and p.name.lower().startswith(('license', 'notice'))]
    for p in paths:
        shutil.copy2(p, dest / (package.replace('/', '_') + '@' + manifest['version'] + '-' + p.name))
    modules.append({'module': package, 'version': manifest['version'], 'license': manifest.get('license'), 'licenses': [p.name for p in paths]})
# Runtime npm tarball does not include a LICENSE; the pinned Go Wails source supplies it.
go_license = next(dest.glob('github.com_wailsapp_wails_v3@*-LICENSE'))
shutil.copy2(go_license, dest / '@wailsio_runtime@3.1.0-LICENSE')
(root / 'licenses' / 'DEPENDENCIES.json').write_text(json.dumps(modules, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
checksums = {}
for name in ['ffmpeg.exe', 'ffprobe.exe']:
    with (root / 'tools' / name).open('rb') as stream:
        checksums[name] = hashlib.file_digest(stream, 'sha256').hexdigest()
(root / 'licenses' / 'FFmpeg-SHA256.json').write_text(json.dumps(checksums, indent=2) + '\n', encoding='utf-8')
print(f'Collected notices for {len(modules)} dependencies.')
