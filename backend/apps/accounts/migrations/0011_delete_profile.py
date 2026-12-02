
from django.db import migrations


class Migration(migrations.Migration):

    dependencies = [
        ("accounts", "0010_phone_login_code"),
        ("activities", "0002_alter_activity_registrar"),
        ("assignments", "0010_alter_assignment_created_by_and_more"),
        ("authorization", "0002_alter_roleassignment_profile"),
        ("commendations", "0003_alter_commendation_registrar"),
        ("contact_types", "0002_alter_contactmethod_profile"),
        ("document", "0002_alter_document_profile"),
        ("inventory", "0033_alter_serialmovement_after_holder_and_more"),
        ("leaves", "0004_alter_leaverequest_requester"),
        ("organisation", "0006_alter_positionassignment_profile_and_more"),
        ("requests", "0003_alter_administrativerequest_requester"),
        ("workflow", "0010_alter_workflowinstance_subject_owner_and_more"),
    ]

    # الصنف انتقل إلى profile.Profile (profile.0003)؛ الجدول accounts_profile يبقى كما هو ولا يُحذف
    operations = [
        migrations.SeparateDatabaseAndState(
            state_operations=[migrations.DeleteModel(name="Profile")],
            database_operations=[],
        ),
    ]
