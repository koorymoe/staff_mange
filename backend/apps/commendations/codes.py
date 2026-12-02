VIEW = "commendations.view_commendation"
REGISTER = "commendations.register_commendation"
CANCEL = "commendations.cancel_commendation"
ACKNOWLEDGE = "commendations.acknowledge_duplicate"
# منفصلان عن العرض: من يرى الكتب لا يفتح وثائقها ولا يرى التقارير إلا بمنحهما صراحة.
VIEW_ATTACHMENT = "commendations.view_attachment"
VIEW_REPORTS = "commendations.view_reports"

COMMENDATION_CODES = (VIEW, REGISTER, CANCEL, ACKNOWLEDGE, VIEW_ATTACHMENT, VIEW_REPORTS)

# رمز تعريف المسار الذي تمر به الكتب؛ يبنيه المدير من صفحة «مسارات العمل» لموضوع «كتاب شكر وتقدير».
WORKFLOW_CODE = "commendation-review"
