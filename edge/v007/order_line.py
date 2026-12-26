"""Keep the package name and its existing entitlements together in My > Orders."""
from pathlib import Path

SCRIPT = 'app.faf3b29ef307.js'
FILES = (SCRIPT,)


def render(name, blob):
    if name != SCRIPT:
        return blob
    text = blob.decode()
    start = text.index('function accountOrders(i){')
    end = text.index('function ledgerOverview(',start)
    orders = text[start:end]
    a = orders.index('${m(c.packageName||c.type)} · ')
    b = orders.index('${["pending","review"].includes(c.status)?go(c)',a)
    assert '<em class="tagb ' in orders[a:b] and '<br>${m(Ia(c))}' in orders[a:b]
    line = '''${m([c.packageName||c.type,Ia(c)].filter(Boolean).join(" · "))}${c.status==="paid"?"":` <em class="tagb warn">${{pending:"待支付",review:"待核实",rejected:"已驳回"}[c.status]||"待确认"}</em>`}'''
    return (text[:start+a]+line+text[start+b:]).encode()


if __name__ == '__main__':
    base=Path(__file__).resolve().parent
    stage=base.parent/'v007-order-line'/'WenyinLocal'/'web'
    current=base.parents[1]/'outputs'/'WenyinLocal'/'web'
    stage.mkdir(parents=True,exist_ok=True)
    (stage/SCRIPT).write_bytes(render(SCRIPT,(current/SCRIPT).read_bytes()))
