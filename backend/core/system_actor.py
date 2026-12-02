from dataclasses import dataclass


@dataclass(frozen=True)
class SystemActor:
    operation: str

    is_authenticated = False

    def __post_init__(self):
        if not isinstance(self.operation, str) or not self.operation.strip():
            raise ValueError("A system actor needs the name of the operation it performs.")

    def __str__(self):
        return f"system:{self.operation}"


def system_actor(operation):
    return SystemActor(operation)
