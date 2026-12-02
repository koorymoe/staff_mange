from django.db import migrations

# Model and queryset guards stop Django code; this stops everything else (raw SQL, shells, other clients).
# The only change allowed is on_delete=SET_NULL clearing the actor or the target type. TRUNCATE is
# deliberately not blocked, so test databases can still be flushed.
CREATE = """
CREATE FUNCTION audit_auditlog_immutable() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'audit log rows cannot be deleted' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF (NEW.actor_id IS NOT NULL AND NEW.actor_id IS DISTINCT FROM OLD.actor_id)
        OR (NEW.target_content_type_id IS NOT NULL
            AND NEW.target_content_type_id IS DISTINCT FROM OLD.target_content_type_id)
        OR (NEW.id, NEW.created_at, NEW.updated_at, NEW.action, NEW.target_object_id, NEW.ip_address,
            NEW.device_type, NEW.device_name, NEW.browser, NEW.user_agent, NEW.changes)
            IS DISTINCT FROM
           (OLD.id, OLD.created_at, OLD.updated_at, OLD.action, OLD.target_object_id, OLD.ip_address,
            OLD.device_type, OLD.device_name, OLD.browser, OLD.user_agent, OLD.changes)
    THEN
        RAISE EXCEPTION 'audit log rows cannot be modified' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER audit_auditlog_immutable
BEFORE UPDATE OR DELETE ON audit_auditlog
FOR EACH ROW EXECUTE FUNCTION audit_auditlog_immutable();
"""

DROP = """
DROP TRIGGER IF EXISTS audit_auditlog_immutable ON audit_auditlog;
DROP FUNCTION IF EXISTS audit_auditlog_immutable();
"""


class Migration(migrations.Migration):
    dependencies = [
        ("audit", "0001_initial"),
    ]

    operations = [
        migrations.RunSQL(CREATE, reverse_sql=DROP),
    ]
