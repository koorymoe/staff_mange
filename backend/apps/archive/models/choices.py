from django.db import models


class Direction(models.TextChoices):
    INCOMING = "IN", "وارد"
    OUTGOING = "OUT", "صادر"


APPLIES_TO = [*Direction.choices, ("BOTH", "الوارد والصادر")]
