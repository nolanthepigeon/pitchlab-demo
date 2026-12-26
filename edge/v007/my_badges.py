"""Use the workbench badge design for the existing My membership labels."""
from pathlib import Path

SCRIPT = 'app.faf3b29ef307.js'
FILES = (SCRIPT, 'app.css')

STYLE = """
.my-account .my-memberships>.badge{display:inline-block;margin-left:0;line-height:24px}
.my-account .my-memberships>.member-trial{color:#ffb347;border-color:#704816;background:#36220a}
.my-account .my-memberships>.member-eval{color:var(--grn);border-color:#166a4c;background:#083022}
"""

def render(name, blob):
    if name not in FILES:
        return blob
    text = blob.decode()

    def replace(before, after):
        nonlocal text
        if text.count(before) != 1:
            raise ValueError('Unexpected membership markup near ' + before[:70])
        text = text.replace(before,after,1)

    if name == SCRIPT:
        replace('''  return `<div class="my-memberships">${labels.map(label=>`<b>${label}</b>`).join("")}</div>`;''',
                '''  const styles={"试用会员":"member-trial","策略会员":"member-strategy","数据会员":"member-data","方案评估会员":"member-eval"};
  return `<div class="my-memberships">${labels.map(label=>`<b class="badge ${styles[label]||"l0"}">${label}</b>`).join("")}</div>`;''')
    else:
        replace('.my-account .my-memberships{display:flex;flex-wrap:wrap;gap:6px 16px;',
                '.my-account .my-memberships{display:flex;flex-wrap:wrap;gap:6px;')
        for kind in ('strategy','data'):
            # Share the declaration with the header, including its exact color and shadow.
            selector='.tb .kpis .badge.member-'+kind
            replace(selector+'{',selector+',.my-account .my-memberships>.badge.member-'+kind+'{')
        text += STYLE
    return text.encode()


if __name__=='__main__':
    base=Path(__file__).resolve().parent
    stage=base.parent/'v007-my-badges'/'WenyinLocal'/'web'
    current=base.parents[1]/'outputs'/'WenyinLocal'/'web'
    stage.mkdir(parents=True,exist_ok=True)
    for name in FILES:
        (stage/name).write_bytes(render(name,(current/name).read_bytes()))
