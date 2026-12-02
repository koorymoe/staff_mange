from django.db import connection
from django.db.migrations.executor import MigrationExecutor
from django.test import TransactionTestCase

WORKFLOW_TABLES = {
    "workflow_workflowdefinition", "workflow_workflowstep", "workflow_workflowtransition",
    "workflow_workflowinstance", "workflow_workflowtask", "workflow_workflowevent", "workflow_workflowtransitioncondition",
}
TRIGGERS = {
    "workflow_definition_frozen", "workflow_step_frozen", "workflow_transition_frozen",
    "workflow_instance_guard", "workflow_task_guard", "workflow_event_immutable", "workflow_transition_condition_frozen",
}


def _state():
    with connection.cursor() as cursor:
        cursor.execute("SELECT tablename FROM pg_tables WHERE tablename LIKE 'workflow\\_%%'")
        tables = {row[0] for row in cursor.fetchall()}
        cursor.execute("SELECT tgname FROM pg_trigger WHERE NOT tgisinternal AND tgname LIKE 'workflow\\_%%'")
        triggers = {row[0] for row in cursor.fetchall()}
        cursor.execute("SELECT proname FROM pg_proc WHERE proname LIKE 'workflow\\_%%'")
        functions = {row[0] for row in cursor.fetchall()}
    return tables, triggers, functions


class MigrationReversalTests(TransactionTestCase):

    serialized_rollback = True

    def migrate(self, target):
        executor = MigrationExecutor(connection)
        executor.loader.build_graph()
        executor.migrate([target])

    def test_backwards_to_zero_and_forwards_again(self):
        latest = MigrationExecutor(connection).loader.graph.leaf_nodes("workflow")[0]
        self.assertEqual(_state()[0], WORKFLOW_TABLES)
        try:
            self.migrate(("workflow", "0002_definition_integrity"))
            tables, triggers, functions = _state()
            self.assertEqual(tables, WORKFLOW_TABLES - {"workflow_workflowinstance", "workflow_workflowtask", "workflow_workflowevent",
                                                        "workflow_workflowtransitioncondition"})
            self.assertEqual(triggers, {"workflow_definition_frozen", "workflow_step_frozen", "workflow_transition_frozen"})
            self.migrate(("workflow", None))
            self.assertEqual(_state(), (set(), set(), set()))
        finally:
            self.migrate(latest)
        tables, triggers, _functions = _state()
        self.assertEqual((tables, triggers), (WORKFLOW_TABLES, TRIGGERS))
