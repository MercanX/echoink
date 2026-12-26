class WorkerError(Exception):
    """kind değerleri Go tarafındaki core.Kind ile aynıdır."""

    def __init__(self, kind: str, message: str):
        super().__init__(message)
        self.kind = kind
