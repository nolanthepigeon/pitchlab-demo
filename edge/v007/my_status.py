"""V007 membership drawer and player metric readability."""
from pathlib import Path

SCRIPT = "app.faf3b29ef307.js"
FILES = (SCRIPT, "app.css")

MEMBERSHIPS = '''function accountMembership(user){
  const current=user.strategySources?.[user.currentDate];
  const source=current?.accountingKind||current?.kind;
  const labels=[];
  if(user.trialStrategyUses>0||user.evalTrialRemaining>0||source==="trial"||source==="trial_bonus"||
     (user.trialDataSubscription&&bs(user)))labels.push("试用会员");
  if(user.paidStrategyUses>0||source==="strategy")labels.push("策略会员");
  if(user.paidDataSubscription&&bs(user))labels.push("数据会员");
  // evalSelfRemaining also counts legacy grants. Trial and daily reviews are separate.
  if((user.evalPurchasedRemaining??Math.max(0,(user.evalSelfRemaining||0)-(user.evalLegacyTotal||0)))>0)labels.push("方案评估会员");
  if(!labels.length)labels.push("基础用户");
  return `<div class="my-memberships">${labels.map(label=>`<b>${label}</b>`).join("")}</div>`;
}
'''


def render(name, blob):
    if name not in FILES:
        return blob
    text = blob.decode()

    def replace(old, new):
        nonlocal text
        if text.count(old) != 1:
            raise ValueError(f"Unexpected My drawer markup in {name} near {old[:60]}")
        text = text.replace(old, new, 1)

    def between(start, stop, new):
        a = text.index(start)
        b = text.index(stop, a)
        replace(text[a:b], new)

    if name == SCRIPT:
        replace('wt?`<table class="kt"><tbody>', 'wt?`<table class="kt player-leaders"><tbody>')
        replace('j=E?.leaders?.length?`<table class="kt">', 'j=E?.leaders?.length?`<table class="kt player-leaders">')
        between("function accountMembership(", "function accountOrders(", MEMBERSHIPS)
        replace('<span class="my-action"><span>展开</span><span>折叠</span></span>', '')
        replace('''        ${accountUsage(user)}
        <details data-my="usage">${accountSummary("消耗明细")}${accountMembership(user)}</details>''',
                '''        ${accountMembership(user)}
        <details data-my="usage">${accountSummary("消耗明细")}${accountUsage(user)}</details>''')
    else:
        between('.my-account .my-action{', '.my-account details details{',
                '.my-account .my-memberships{display:flex;flex-wrap:wrap;gap:6px 16px;margin-top:10px}\n')
        replace('.my-account .me-c,.my-account .olist,', '.my-account details details>.my-usage,.my-account .olist,')
        between('.my-account .me-c{', '.my-account .olist div{', '')
        text += '\n#rep .kt.player-leaders td{white-space:normal;overflow-wrap:anywhere}\n'
    return text.encode()


def member_data(text):
    key="                   evalSelfRemaining=self_remaining, evalTrialRemaining=trial_remaining,"
    assert text.count(key)==1
    return text.replace(key, key+"\n                   evalPurchasedRemaining=sum(item['remaining'] for item in evaluations if item['kind']=='self'),",1)


if __name__ == "__main__":
    base = Path(__file__).resolve().parent
    src = base.parents[1] / "outputs/WenyinLocal/web"
    dst = base / "WenyinLocal/web"
    dst.mkdir(parents=True, exist_ok=True)
    for filename in FILES:
        (dst / filename).write_bytes(render(filename, (src / filename).read_bytes()))
    (dst.parent/"member_orders.py").write_text(member_data((src.parent/"member_orders.py").read_text()))
