"""Health of a public feed. A skipped query cannot advance its success time."""
import time


def observation(previous=None, *, attempted=0, succeeded=0, matched=0, skipped=0, stamp=None):
    stamp = stamp or int(time.time()*1000)
    last = (previous or {}).get('lastSuccess')
    if not attempted:
        status = 'idle'
    elif not succeeded:
        status = 'failed'
    elif succeeded < attempted:
        status = 'partial'
    else:
        status = 'ok'
    return dict(status=status, checked=stamp, lastSuccess=stamp if succeeded else last,
                attempted=attempted, succeeded=succeeded, matched=matched, skipped=skipped)


def result(providers):
    records = [v for v in providers if v.get('attempted')]
    if not any(v.get('succeeded') for v in records):
        return 'failed' if records else 'idle'
    return 'partial' if any(v['status'] != 'ok' for v in records) else 'ok'
