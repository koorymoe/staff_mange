# What would rewrite a letter's history is refused by the database itself, whoever writes — a service, the Admin, a
# QuerySet.update() or SQL:
#
# - a sent letter keeps its content, type, sender, target, structure version, author and creation time; only its
#   current recipient, status and closing time move (the services move them), and a CLOSED letter never changes again;
# - a letter is never deleted;
# - a route step is never changed or deleted.
#
# Each refusal is an integrity_constraint_violation (Django's IntegrityError). Schema only: nothing is seeded.
from django.db import migrations

CORRESPONDENCE_GUARD = """
CREATE FUNCTION correspondence_guard() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'letters are never deleted' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF OLD.status = 'CLOSED' THEN
        RAISE EXCEPTION 'letter % is closed and cannot be modified', OLD.id USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF (NEW.id, NEW.created_at, NEW.subject, NEW.body, NEW.correspondence_type_id, NEW.sender_position_id,
        NEW.requested_target_position_id, NEW.structure_version_id, NEW.created_by_id)
       IS DISTINCT FROM
       (OLD.id, OLD.created_at, OLD.subject, OLD.body, OLD.correspondence_type_id, OLD.sender_position_id,
        OLD.requested_target_position_id, OLD.structure_version_id, OLD.created_by_id) THEN
        RAISE EXCEPTION 'a sent letter keeps its content, sender, target and structure'
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER correspondence_guard
    BEFORE UPDATE OR DELETE ON correspondence_correspondence
    FOR EACH ROW EXECUTE FUNCTION correspondence_guard();
"""

ROUTE_STEP_IMMUTABLE = """
CREATE FUNCTION correspondence_route_step_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'route steps are history: never changed or deleted' USING ERRCODE = 'integrity_constraint_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER correspondence_route_step_immutable
    BEFORE UPDATE OR DELETE ON correspondence_correspondenceroutestep
    FOR EACH ROW EXECUTE FUNCTION correspondence_route_step_immutable();
"""


class Migration(migrations.Migration):

    dependencies = [
        ("correspondence", "0001_initial"),
    ]

    operations = [
        migrations.RunSQL(
            CORRESPONDENCE_GUARD,
            reverse_sql="DROP TRIGGER correspondence_guard ON correspondence_correspondence; DROP FUNCTION correspondence_guard();",
        ),
        migrations.RunSQL(
            ROUTE_STEP_IMMUTABLE,
            reverse_sql=(
                "DROP TRIGGER correspondence_route_step_immutable ON correspondence_correspondenceroutestep; "
                "DROP FUNCTION correspondence_route_step_immutable();"
            ),
        ),
    ]
