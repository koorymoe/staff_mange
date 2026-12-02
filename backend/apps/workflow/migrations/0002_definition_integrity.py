from django.db import migrations

# What the database itself holds to, past any Django code (raw SQL, shells, QuerySet.update(), other clients):
#
# 1. A transition joins steps of its own definition: each (step, definition) pair it holds must be a step of that
#    definition — a composite foreign key onto the step's unique (id, definition_id). Checked at once, not deferred.
# 2. A published definition is frozen. A draft may change, become ACTIVE, or be deleted (when nothing PROTECTs it);
#    an ACTIVE one may only become ARCHIVED, nothing else in it changing; an ARCHIVED one never changes and neither
#    is deleted. Steps and transitions are inserted, changed or deleted only while their definition is a draft — the
#    definition row is locked FOR SHARE first, so a publication under way is waited for and then seen.
# TRUNCATE is deliberately not blocked, so test databases can still be flushed.

CREATE = """
ALTER TABLE workflow_workflowtransition
    ADD CONSTRAINT workflow_transition_from_step_in_definition
    FOREIGN KEY (from_step_id, definition_id) REFERENCES workflow_workflowstep (id, definition_id);
ALTER TABLE workflow_workflowtransition
    ADD CONSTRAINT workflow_transition_to_step_in_definition
    FOREIGN KEY (to_step_id, definition_id) REFERENCES workflow_workflowstep (id, definition_id);

CREATE FUNCTION workflow_definition_frozen() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'DRAFT' THEN
            RAISE EXCEPTION 'workflow definition % is % and cannot be deleted', OLD.id, OLD.status
                USING ERRCODE = 'integrity_constraint_violation';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.status = 'DRAFT' AND NEW.status IN ('DRAFT', 'ACTIVE') THEN
        RETURN NEW;
    END IF;
    IF OLD.status = 'ACTIVE' AND NEW.status = 'ARCHIVED'
        AND (NEW.id, NEW.created_at, NEW.code, NEW.name_en, NEW.name_ar, NEW.subject_type, NEW.version,
             NEW.activated_at, NEW.predecessor_id)
            IS NOT DISTINCT FROM
            (OLD.id, OLD.created_at, OLD.code, OLD.name_en, OLD.name_ar, OLD.subject_type, OLD.version,
             OLD.activated_at, OLD.predecessor_id)
    THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'workflow definition % is % and cannot be modified', OLD.id, OLD.status
        USING ERRCODE = 'integrity_constraint_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER workflow_definition_frozen
BEFORE UPDATE OR DELETE ON workflow_workflowdefinition
FOR EACH ROW EXECUTE FUNCTION workflow_definition_frozen();

CREATE FUNCTION workflow_definition_part_frozen() RETURNS trigger AS $$
DECLARE
    definition_ids bigint[] := ARRAY[]::bigint[];
BEGIN
    IF TG_OP IN ('UPDATE', 'DELETE') THEN
        definition_ids := definition_ids || OLD.definition_id;
    END IF;
    IF TG_OP IN ('INSERT', 'UPDATE') THEN
        definition_ids := definition_ids || NEW.definition_id;
    END IF;
    PERFORM 1 FROM workflow_workflowdefinition WHERE id = ANY(definition_ids) ORDER BY id FOR SHARE;
    IF EXISTS (SELECT 1 FROM workflow_workflowdefinition WHERE id = ANY(definition_ids) AND status <> 'DRAFT') THEN
        RAISE EXCEPTION 'the % belongs to a published workflow definition and cannot be changed', TG_TABLE_NAME
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER workflow_step_frozen
BEFORE INSERT OR UPDATE OR DELETE ON workflow_workflowstep
FOR EACH ROW EXECUTE FUNCTION workflow_definition_part_frozen();

CREATE TRIGGER workflow_transition_frozen
BEFORE INSERT OR UPDATE OR DELETE ON workflow_workflowtransition
FOR EACH ROW EXECUTE FUNCTION workflow_definition_part_frozen();
"""

DROP = """
DROP TRIGGER IF EXISTS workflow_transition_frozen ON workflow_workflowtransition;
DROP TRIGGER IF EXISTS workflow_step_frozen ON workflow_workflowstep;
DROP FUNCTION IF EXISTS workflow_definition_part_frozen();
DROP TRIGGER IF EXISTS workflow_definition_frozen ON workflow_workflowdefinition;
DROP FUNCTION IF EXISTS workflow_definition_frozen();
ALTER TABLE workflow_workflowtransition DROP CONSTRAINT IF EXISTS workflow_transition_to_step_in_definition;
ALTER TABLE workflow_workflowtransition DROP CONSTRAINT IF EXISTS workflow_transition_from_step_in_definition;
"""


class Migration(migrations.Migration):
    dependencies = [
        ("workflow", "0001_initial"),
    ]

    operations = [
        migrations.RunSQL(CREATE, reverse_sql=DROP),
    ]
