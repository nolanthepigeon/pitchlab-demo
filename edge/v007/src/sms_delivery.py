"""Local-only SMS verification configuration."""

PROVIDER = 'local_fixed'
FIXED_CODE = '888888'


class NotConfigured(Exception):
    pass


def send_code(phone, code):
    """Return True only after the configured service has accepted the message."""
    raise NotConfigured()
