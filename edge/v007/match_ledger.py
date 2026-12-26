"""Keep the saved ceiling consistent with M0 and the calculator for split singles."""

def adapt(name,text):
    if name!='local_ledger.py':
        return text
    marker="                        provenance=dict(strategyDate=day,"
    assert text.count(marker)==1
    return text.replace(marker,"""                        # Two mutually exclusive singles cannot both pay out.
                        if (body['passes']==['single'] and len(legs)==2
                                and len({(leg['m'],leg['play']) for leg in legs})==1):
                            maxprize=max(prize_fen(note_units(legs,note,body['multiple']),
                                                  [legs[note[0]]['sp']]) for note in notes)/100
"""+marker)
