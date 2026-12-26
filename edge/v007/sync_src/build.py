"""Install only V007's cloud_sync adapter beside the V007 runtime."""
from pathlib import Path
import sys


def build(dest):
    dest = Path(dest).resolve()
    dest.mkdir(parents=True, exist_ok=True)
    for module in ('cloud_sync.py', 'offer_router.py', 'official_market.py', 'pending_schedule.py', 'match_context.py', 'match_heat.py', 'match_facts.py', 'match_squads.py', 'facts500.py'):
        source = Path(__file__).resolve().with_name(module)
        code = source.read_bytes()
        compile(code, module, 'exec')
        if dest != source.parent:
            (dest / source.name).write_bytes(code)


if __name__ == '__main__':
    if len(sys.argv) != 2:
        raise SystemExit('usage: build.py <target source directory>')
    build(sys.argv[1])
