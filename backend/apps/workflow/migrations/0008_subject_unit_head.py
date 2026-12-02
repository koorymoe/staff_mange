# مقعد «رئيس وحدة صاحب المعاملة» (SUBJECT_HEAD): المنصب القيادي الفعّال الوحيد في الوحدة، يُحسب عند فتح المهمة.
# تغيير الخيارات لا يُنتج SQL؛ ما يتغير في القاعدة هو قيدا CHECK على الخطوة والمهمة فقط. لا عمود يتغير، ولا trigger.

from django.db import migrations, models

STRATEGIES = [
    ("NONE", "Nobody"), ("UNIT", "A unit"), ("POSITION", "A position"), ("SUBJECT_UNIT", "The subject's unit"),
    ("SUBJECT_HEAD", "The head of the subject's unit"),
]


class Migration(migrations.Migration):

    dependencies = [
        ("workflow", "0007_subject_registry"),
    ]

    operations = [
        migrations.RemoveConstraint(model_name="workflowstep", name="workflow_step_assignment_matches_strategy"),
        migrations.RemoveConstraint(model_name="workflowtask", name="workflow_task_seat_matches_strategy"),
        migrations.AlterField(
            model_name="workflowstep",
            name="assignment_strategy",
            field=models.CharField(choices=STRATEGIES, default="NONE", max_length=16),
        ),
        migrations.AlterField(
            model_name="workflowtask",
            name="assignment_strategy",
            field=models.CharField(choices=STRATEGIES, max_length=16),
        ),
        migrations.AddConstraint(
            model_name="workflowstep",
            constraint=models.CheckConstraint(
                condition=models.Q(
                    models.Q(("assignment_strategy__in", ["NONE", "SUBJECT_UNIT", "SUBJECT_HEAD"]), ("position__isnull", True), ("unit__isnull", True)),
                    models.Q(("assignment_strategy", "UNIT"), ("position__isnull", True), ("unit__isnull", False)),
                    models.Q(("assignment_strategy", "POSITION"), ("position__isnull", False)),
                    _connector="OR",
                ),
                name="workflow_step_assignment_matches_strategy",
            ),
        ),
        migrations.AddConstraint(
            model_name="workflowtask",
            constraint=models.CheckConstraint(
                condition=models.Q(
                    models.Q(("assigned_position__isnull", True), ("assigned_unit__isnull", True), ("assignment_strategy", "NONE")),
                    models.Q(("assigned_position__isnull", True), ("assigned_unit__isnull", False), ("assignee__isnull", True), ("assignment_strategy", "UNIT")),
                    models.Q(("assigned_position__isnull", False), ("assignee__isnull", True), ("assignment_strategy", "POSITION")),
                    models.Q(("assigned_position__isnull", True), ("assignee__isnull", True), ("assignment_strategy", "SUBJECT_UNIT")),
                    models.Q(("assigned_position__isnull", False), ("assignee__isnull", True), ("assignment_strategy", "SUBJECT_HEAD")),
                    models.Q(("assigned_position__isnull", True), ("assignee__isnull", True), ("assignment_strategy", "SUBJECT_HEAD"),
                             models.Q(("blocked_reason", ""), _negated=True)),
                    _connector="OR",
                ),
                name="workflow_task_seat_matches_strategy",
            ),
        ),
    ]
