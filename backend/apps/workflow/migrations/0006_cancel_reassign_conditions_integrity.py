from django.db import migrations

# What the database holds the new parts to, past any Django code:
#
# 1. A transition's condition belongs to that transition's own definition (a composite key onto the transition's
#    unique (id, definition_id)), and is frozen with it: inserted, changed or deleted only while the definition is a
#    draft — the trigger function that already guards steps and transitions (migration 0002), reused as it is.
# 2. An event names tasks of its own run only: its task and, for a reassignment, its previous task (composite keys onto
#    the task's unique (id, instance_id)).
# TRUNCATE is deliberately not blocked, so test databases can still be flushed.

CREATE = """
ALTER TABLE workflow_workflowtransitioncondition
    ADD CONSTRAINT workflow_transition_condition_in_definition
    FOREIGN KEY (transition_id, definition_id) REFERENCES workflow_workflowtransition (id, definition_id);

CREATE TRIGGER workflow_transition_condition_frozen
BEFORE INSERT OR UPDATE OR DELETE ON workflow_workflowtransitioncondition
FOR EACH ROW EXECUTE FUNCTION workflow_definition_part_frozen();

ALTER TABLE workflow_workflowevent
    ADD CONSTRAINT workflow_event_task_in_instance
    FOREIGN KEY (task_id, instance_id) REFERENCES workflow_workflowtask (id, instance_id);
ALTER TABLE workflow_workflowevent
    ADD CONSTRAINT workflow_event_previous_task_in_instance
    FOREIGN KEY (previous_task_id, instance_id) REFERENCES workflow_workflowtask (id, instance_id);
"""

DROP = """
ALTER TABLE workflow_workflowevent DROP CONSTRAINT IF EXISTS workflow_event_previous_task_in_instance;
ALTER TABLE workflow_workflowevent DROP CONSTRAINT IF EXISTS workflow_event_task_in_instance;
DROP TRIGGER IF EXISTS workflow_transition_condition_frozen ON workflow_workflowtransitioncondition;
ALTER TABLE workflow_workflowtransitioncondition DROP CONSTRAINT IF EXISTS workflow_transition_condition_in_definition;
"""


class Migration(migrations.Migration):
    dependencies = [
        ("workflow", "0005_cancel_reassign_conditions"),
    ]

    operations = [
        migrations.RunSQL(CREATE, reverse_sql=DROP),
    ]
