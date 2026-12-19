"""Python workflows embedded in the Spanflow executable."""
import argparse
import json
import os
import re
import subprocess
import sys
from itertools import islice
from pathlib import Path

MIN_PYTHON = (3, 11)
if sys.version_info < MIN_PYTHON:
    print("Python 3.11+ required", file=sys.stderr)
    sys.exit(2)

PRIVATE = re.compile(
    r'(^|[./\\_-])(env|credentials?|secrets?|passwd|passwords?|auth|api[_-]?key|'
    r'private[_-]?key|access[_-]?token|tokens?|id_rsa|id_ed25519|cookies?|keyring|'
    r'config|settings|netrc|npmrc|piprc|pem|p12|key|pfx|jks|kdbx|ppk)([./\\_-]|$)|凭证|密码|密钥',
    re.IGNORECASE)
MARKERS = {
    'agents.md', 'readme.md', 'pyproject.toml', 'package.json', 'requirements.txt',
    'cargo.toml', 'go.mod', 'makefile', 'src', 'tests', 'test', 'pom.xml',
    'pnpm-lock.yaml', 'package-lock.json', 'uv.lock', 'yarn.lock', 'app.py', 'app.js',
}
ENTRY = re.compile(r'(dev|main|flow|build|test|verify|check|smoke|export|run|test_.+)'
                   r'\.(py|ps1|mjs|js|cjs|cmd|sh|go|rs|ts)', re.IGNORECASE)


def emit(value):
    print(json.dumps(value, ensure_ascii=False, separators=(',', ':')))


def local(name, suffixes=None):
    for raw in (os.fspath(name), os.path.abspath(name)):
        if (raw.replace('\\', '/').startswith('//') or '://' in raw
                or ':' in raw[len(Path(raw).drive):] or PRIVATE.search(raw)):
            raise ValueError('expected an explicit non-sensitive local path')
    p = Path(name).resolve(strict=True)
    if p.drive.startswith('\\') or PRIVATE.search(str(p)):
        raise ValueError('unsupported target')
    if suffixes and (not p.is_file() or p.suffix.lower() not in suffixes):
        raise ValueError('unexpected file type')
    if not suffixes and not p.is_dir():
        raise ValueError('expected a directory')
    return p


def first_lines(base, name):
    p = local(base / name, {'.md'})
    if not p.is_relative_to(base):
        raise ValueError('file outside project')
    with p.open(encoding='utf-8-sig') as stream:
        return ''.join(islice(stream, 30)).rstrip()


def start(args):
    base = local(args.directory)
    result = {'root': str(base)}
    if (base / 'STATUS.md').is_file():
        result['status'] = first_lines(base, 'STATUS.md')
    result['entries'] = sorted(p.name for p in base.iterdir()
                               if not PRIVATE.search(p.name)
                               and (p.name.lower() in MARKERS or ENTRY.fullmatch(p.name)))
    if (base / '.git').exists() and not args.no_git:
        git = os.environ.get('SPANFLOW_GIT_PATH')
        if not git:
            raise FileNotFoundError('Git not found. Use --no-git to skip status.')
        cmd = [git, '--no-optional-locks', '-c', 'core.fsmonitor=false',
               '-c', 'core.quotepath=false', 'status', '--short', '--no-renames',
               '--untracked-files=normal', '--ignore-submodules=all']
        proc = subprocess.run(cmd, cwd=base, timeout=45, check=False,
                              stdin=subprocess.DEVNULL, capture_output=True)
        if proc.returncode:
            emit({**result, 'git_error': proc.returncode})
            return proc.returncode
        changed = proc.stdout.decode('utf8', 'replace').splitlines()
        visible = [line for line in changed if not PRIVATE.search(line[3:])][:12]
        result['git'] = {'changed': len(changed), 'first': visible,
                         'omitted': len(changed) - len(visible)}
    if args.brief or args.brief_file:
        brief = args.brief_file or 'BRIEF.md'
        result['brief'] = first_lines(base, brief) if args.brief_file or (base / brief).is_file() else ''
    emit(result)
    return 0


def code(args):
    """Read Python definitions without importing the target."""
    import ast
    import tokenize
    path = local(args.file, {'.py', '.pyi'})
    with tokenize.open(path) as f:
        source = f.read()
    lines = source.split('\n')
    tree = ast.parse(source)
    found = {}
    definitions = (ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)

    def visit(node, parent):
        for child in ast.iter_child_nodes(node):
            name = parent
            if isinstance(child, definitions):
                name = parent + '.' + child.name if parent else child.name
                first = min([child.lineno] + [d.lineno for d in child.decorator_list])
                found.setdefault(name, []).append((first, child.end_lineno))
            visit(child, name)
    visit(tree, '')
    missing = []
    spans = set()
    for name in dict.fromkeys(args.names):
        hits = [(key, lo, hi) for key, values in found.items()
                if key == name or ('.' not in name and key.split('.')[-1] == name)
                for lo, hi in values]
        if len(hits) != 1:
            missing.append({'query': name, 'matches': [f'{k}@{lo}' for k, lo, _ in hits[:12]],
                            'count': len(hits)})
        else:
            spans.add(hits[0][1:])
    prior = 0
    for lo, hi in sorted(spans):
        if hi <= prior:
            continue
        print(f'{path.name}:{lo}-{hi}')
        body = lines[lo-1:hi]
        n = args.lines
        if n and len(body) > n:
            k = max(1, n // 2)
            print('\n'.join(body[:n-k] + [f'… {len(body)-n} lines omitted …'] + body[-k:]))
        else:
            print('\n'.join(body))
        prior = hi
    if missing:
        emit({'unresolved': missing})
        return 1
    return 0


INDEX = 'SPANFLOW_INDEX.md'
MARK = '<!-- generated by spanflow -->'
LINK = re.compile(r'\[\[([^\]\n]+)\]\]')


def trusted(root, scripts):
    """Explicit opt-in only. These scripts execute with the caller's privileges."""
    import contextlib
    import runpy
    if not Path(scripts).is_absolute():
        raise ValueError('pass an absolute directory for trusted scripts')
    directory = local(scripts)
    program = [local(directory / f, {'.py'}) for f in ('update_index.py', 'lint_vault.py')]
    if any(p.parent != directory for p in program):
        raise ValueError('unexpected script location')
    with contextlib.chdir(root):
        sys.path.insert(0, str(directory))
        for p in program:
            sys.argv = [str(p)]
            try:
                runpy.run_path(str(p), run_name='__main__')
            except SystemExit as e:
                if e.code:
                    return e.code
    return 0


def write_index(root, notes):
    import tempfile
    dest = root / INDEX
    if dest.is_symlink():
        raise ValueError('refusing to replace index link')
    if dest.exists():
        with dest.open(encoding='utf8') as f:
            if f.readline().rstrip() != MARK:
                raise ValueError('index not owned by Spanflow')
    data = [MARK, '# Notes', ''] + [f'- [[{n}]]' for n in notes]
    with tempfile.NamedTemporaryFile(mode='w', encoding='utf8', newline='\n',
                                     dir=root, delete=False) as tmp:
        tmp.write('\n'.join(data) + '\n')
    os.replace(tmp.name, dest)


def vault(args):
    from collections import defaultdict
    from posixpath import normpath
    root = local(args.directory)
    if root == Path(root.anchor):
        raise ValueError('choose a specific note directory')
    if args.trusted_scripts:
        if not args.write_index:
            raise ValueError('--trusted-scripts requires --write-index')
        return trusted(root, args.trusted_scripts)

    def usable(p):
        return (not p.name.startswith('.') and not PRIVATE.search(p.name)
                and not p.is_symlink() and p.resolve(strict=True) == p)

    def abort(error):
        raise error

    notes = {}
    for folder, dirs, files in os.walk(root, onerror=abort):
        base = Path(folder)
        dirs[:] = sorted(d for d in dirs if d != 'node_modules' and usable(base / d))
        for name in files:
            p = base / name
            if (p.suffix.lower() == '.md' and name.casefold() != INDEX.casefold()
                    and usable(p) and p.is_file()):
                notes[p.relative_to(root).with_suffix('').as_posix()] = p

    by_name = defaultdict(list)
    for n in notes:
        by_name[Path(n).name].append(n)
    if args.write_index:
        write_index(root, sorted(notes))
    issues = []
    for n in sorted(notes):
        fence = None
        with notes[n].open(encoding='utf-8-sig') as source:
            for i, line in enumerate(source, 1):
                if line.lstrip().startswith(('~~~', chr(96) * 3)):
                    marker = line.lstrip()[:3]
                    if fence is None or marker == fence:
                        fence = marker if fence is None else None
                    continue
                if fence:
                    continue
                for link in LINK.findall(line):
                    key = link.split('|')[0].split('#')[0].strip()
                    if not key or (Path(key).suffix.lower() in
                                   {'.png', '.gif', '.jpg', '.jpeg', '.pdf', '.webp', '.svg'}):
                        continue
                    key = key.removesuffix('.md')
                    relative = normpath(str(Path(n).parent.as_posix()) + '/' + key)
                    if relative in notes or key in notes:
                        continue
                    matches = by_name.get(key, [])
                    if len(matches) != 1:
                        issues.append({'file': n, 'line': i, 'target': key,
                                       'reason': 'ambiguous' if matches else 'missing'})
    emit({'notes': len(notes), 'index': INDEX if args.write_index else None,
          'issues': len(issues), 'first': issues[:20], 'omitted': max(0, len(issues)-20)})
    return int(bool(issues))


def main():
    parser = argparse.ArgumentParser(prog='spanflow', allow_abbrev=False)
    commands = parser.add_subparsers(required=True)
    p = commands.add_parser('start', allow_abbrev=False)
    p.add_argument('directory', nargs='?', default='.')
    p.add_argument('--brief', action='store_true')
    p.add_argument('--brief-file', help='Markdown file inside the project')
    p.add_argument('--no-git', action='store_true')
    p.set_defaults(func=start)
    p = commands.add_parser('code', allow_abbrev=False)
    p.add_argument('file')
    p.add_argument('names', nargs='+')
    p.add_argument('--lines', type=int, default=80, help='0 for full definitions')
    p.set_defaults(func=code)
    p = commands.add_parser('vault-check', allow_abbrev=False)
    p.add_argument('directory', help='explicit Markdown notebook')
    p.add_argument('--write-index', action='store_true')
    p.add_argument('--trusted-scripts', metavar='ABSOLUTE_DIR',
                   help='execute trusted update_index.py and lint_vault.py instead of built-in checks')
    p.set_defaults(func=vault)
    args = parser.parse_args()
    if getattr(args, 'lines', 0) < 0 or getattr(args, 'lines', 0) == 1:
        parser.error('--lines must be 0 or at least 2')
    try:
        return args.func(args)
    except subprocess.TimeoutExpired:
        emit({'error': 'timeout'})
        return 124
    except (OSError, ValueError, SyntaxError, KeyError, RuntimeError) as exc:
        emit({'error': type(exc).__name__, 'detail': str(exc)[:220]})
        return 2


if __name__ == '__main__':
    sys.exit(main())
