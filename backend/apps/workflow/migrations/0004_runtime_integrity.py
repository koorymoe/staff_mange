from django.db import migrations

# What the database itself holds the runtime to, past any Django code (raw SQL, shells, QuerySet.update()):
#
# 1. An instance carries its definition's own code and subject type (composite key onto the definition's unique
#    (id, code, subject_type)), and its final step is a step of that definition.
# 2. A task is a step of its own instance's version: (instance, definition) and (step, definition) are composite keys.
# 3. A run starts only on an ACTIVE definition (locked FOR SHARE, so a publication under way is waited for) and
#    never changes once finished; its identity (definition, subject, owner, initiator, start) never changes.
# 4. A task opens only on an active run; once DONE or CANCELLED it never changes; its seat and step never change.
# 5. Events are never changed or deleted. Runs and tasks are never deleted.
# TRUNCATE is deliberately not blocked, so test databases can still be flushed.

CREATE = """
ALTER TABLE workflow_workflowinstance
    ADD CONSTRAINT workflow_instance_matches_definition
    FOREIGN KEY (definition_id, workflow_code, subject_type)
    REFERENCES workflow_workflowdefinition (id, code, subject_type);
ALTER TABLE workflow_workflowinstance
    ADD CONSTRAINT workflow_instance_final_step_in_definition
    FOREIGN KEY (final_step_id, definition_id) REFERENCES workflow_workflowstep (id, definition_id);
ALTER TABLE workflow_workflowtask
    ADD CONSTRAINT workflow_task_instance_in_definition
    FOREIGN KEY (instance_id, definition_id) REFERENCES workflow_workflowinstance (id, definition_id);
ALTER TABLE workflow_workflowtask
    ADD CONSTRAINT workflow_task_step_in_definition
    FOREIGN KEY (step_id, definition_id) REFERENCES workflow_workflowstep (id, definition_id);

CREATE FUNCTION workflow_instance_guard() RETURNS trigger AS $$
DECLARE
    definition_status varchar;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'workflow instances are never deleted' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF TG_OP = 'INSERT' THEN
        SELECT status INTO definition_status FROM workflow_workflowdefinition WHERE id = NEW.definition_id FOR SHARE;
        IF definition_status IS DISTINCT FROM 'ACTIVE' OR NEW.status <> 'ACTIVE' THEN
            RAISE EXCEPTION 'a workflow starts only, as ACTIVE, on an ACTIVE definition'
                USING ERRCODE = 'integrity_constraint_violation';
        END IF;
        RETURN NEW;
    END IF;
    IF OLD.status <> 'ACTIVE' THEN
        RAISE EXCEPTION 'workflow instance % has finished and cannot be modified', OLD.id
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF (NEW.id, NEW.created_at, NEW.definition_id, NEW.workflow_code, NEW.subject_type, NEW.subject_id,
        NEW.subject_owner_id, NEW.started_by_id, NEW.started_at)
        IS DISTINCT FROM
       (OLD.id, OLD.created_at, OLD.definition_id, OLD.workflow_code, OLD.subject_type, OLD.subject_id,
        OLD.subject_owner_id, OLD.started_by_id, OLD.started_at)
    THEN
        RAISE EXCEPTION 'a workflow instance keeps its identity' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER workflow_instance_guard
BEFORE INSERT OR UPDATE OR DELETE ON workflow_workflowinstance
FOR EACH ROW EXECUTE FUNCTION workflow_instance_guard();

CREATE FUNCTION workflow_task_guard() RETURNS trigger AS $$
DECLARE
    instance_status varchar;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'workflow tasks are never deleted' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF TG_OP = 'INSERT' THEN
        SELECT status INTO instance_status FROM workflow_workflowinstance WHERE id = NEW.instance_id FOR SHARE;
        IF instance_status IS DISTINCT FROM 'ACTIVE' OR NEW.status NOT IN ('OPEN', 'BLOCKED') THEN
            RAISE EXCEPTION 'a task opens only, live, on an active workflow'
                USING ERRCODE = 'integrity_constraint_violation';
        END IF;
        RETURN NEW;
    END IF;
    IF OLD.status NOT IN ('OPEN', 'BLOCKED') THEN
        RAISE EXCEPTION 'workflow task % is closed and cannot be modified', OLD.id
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    IF (NEW.id, NEW.created_at, NEW.instance_id, NEW.definition_id, NEW.step_id, NEW.assignment_strategy,
        NEW.assigned_unit_id, NEW.assigned_position_id, NEW.assignee_id, NEW.assigned_unit_name,
        NEW.assigned_position_name, NEW.opened_at, NEW.due_at)
        IS DISTINCT FROM
       (OLD.id, OLD.created_at, OLD.instance_id, OLD.definition_id, OLD.step_id, OLD.assignment_strategy,
        OLD.assigned_unit_id, OLD.assigned_position_id, OLD.assignee_id, OLD.assigned_unit_name,
        OLD.assigned_position_name, OLD.opened_at, OLD.due_at)
    THEN
        RAISE EXCEPTION 'a workflow task keeps its step and its seat' USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER workflow_task_guard
BEFORE INSERT OR UPDATE OR DELETE ON workflow_workflowtask
FOR EACH ROW EXECUTE FUNCTION workflow_task_guard();

CREATE FUNCTION workflow_event_immutable() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'workflow events are never changed or deleted' USING ERRCODE = 'integrity_constraint_violation';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER workflow_event_immutable
BEFORE UPDATE OR DELETE ON workflow_workflowevent
FOR EACH ROW EXECUTE FUNCTION workflow_event_immutable();
"""

DROP = """
DROP TRIGGER IF EXISTS workflow_event_immutable ON workflow_workflowevent;
DROP FUNCTION IF EXISTS workflow_event_immutable();
DROP TRIGGER IF EXISTS workflow_task_guard ON workflow_workflowtask;
DROP FUNCTION IF EXISTS workflow_task_guard();
DROP TRIGGER IF EXISTS workflow_instance_guard ON workflow_workflowinstance;
DROP FUNCTION IF EXISTS workflow_instance_guard();
ALTER TABLE workflow_workflowtask DROP CONSTRAINT IF EXISTS workflow_task_step_in_definition;
ALTER TABLE workflow_workflowtask DROP CONSTRAINT IF EXISTS workflow_task_instance_in_definition;
ALTER TABLE workflow_workflowinstance DROP CONSTRAINT IF EXISTS workflow_instance_final_step_in_definition;
ALTER TABLE workflow_workflowinstance DROP CONSTRAINT IF EXISTS workflow_instance_matches_definition;
"""


class Migration(migrations.Migration):
    dependencies = [
        ("workflow", "0003_runtime"),
    ]

    operations = [
        migrations.RunSQL(CREATE, reverse_sql=DROP),
    ]
