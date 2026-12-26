"""Initial public M0 reconstruction with separate, time-bounded local records."""
from copy import deepcopy
import forecast
import reference as ref
import timeline

VERSION = 'M0-v1'
KEY = 'm0Archive'


def project(event, local):
    """Never mix later fusion/momentum adjustments into M0 market probabilities."""
    if event is None:
        return dict(local, sourceAt=None, engineName='历史攻防模型')
    ai = ref.resolve(event, local)
    ai['sourceAt'] = event['at']
    ai['sp'] = event.get('odds')
    if ai.get('engine') in ('M0','crs'):
        ai['algorithm'] = VERSION
        # The original half/full calculation uses a 7x7 finite sum in each half.
        # Keep its unnormalised tail exactly as in the public reference.
        ai['btts'] = sum(sum(row[1:]) for row in ai['grid'][1:])
    return ai


def _previous(archive,key,now,limit):
    frozen=archive.get('locked')
    if not isinstance(frozen,dict) or frozen.get('v')!=1 or frozen.get('identity')!=key[:5]:
        return None
    result=frozen.get('forecast') or {}
    at=frozen.get('at')
    price=result.get('sourceAt')
    if (result.get('algorithm')==VERSION and result.get('basis')=='locked'
        and type(at) is int and type(price) is int and at==result.get('issuedAt')
        and 0<price<=at<=now and at<limit and at-price<180000):
        return frozen
    return None


def predict(game,local,now,target=None):
    """Never edit previous releases' locks, or convert an after-event replay into a lock."""
    key=timeline.identity(game)
    limit=ref.cutoff(game)
    store=game.get(KEY) or {}
    if store.get('version')!=VERSION or store.get('predictionHistoryKey')!=key:
        store={}
    older=_previous(store,key,now,limit)
    event=forecast.permitted(game,now)
    fresh=event.get('at',0) if event else 0
    # A new publication requires a newly collected, complete pre-match price.
    active=(game.get('hg') is None and game.get('ag') is None and game.get('selling')
            and game.get('liveStatus') not in ('live','paused','cancelled','finished')
            and 0<fresh<=now<limit and now-fresh<180000)
    publish=(target is not None and active and (not older or fresh>older['at']))
    frozen=older
    if older and not publish:
        ai=deepcopy(older['forecast'])
    else:
        ai=project(event,local)
        ai['basis']='replay' if game.get('hg') is not None or now>=limit else 'live'
        if publish and ai.get('algorithm')==VERSION:
            ai.update(basis='locked',issuedAt=now)
            frozen=dict(v=1,at=now,identity=key[:5],forecast=deepcopy(ai))
        elif older:
            ai=deepcopy(older['forecast'])
    view=dict(game,locked=frozen,predictionHistory=store.get('predictionHistory',[]),
              predictionHistoryKey=key)
    points=timeline.collect(view,now,older)
    if target is not None and frozen and timeline.identity(target)==key:
        target[KEY]=dict(version=VERSION,locked=frozen,predictionHistoryKey=key,predictionHistory=points)
    return ai,points

