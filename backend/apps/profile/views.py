from django.core.exceptions import ObjectDoesNotExist, PermissionDenied as DjangoPermissionDenied
from django.core.exceptions import ValidationError as DjangoValidationError
from rest_framework import status
from rest_framework.exceptions import NotFound, PermissionDenied, ValidationError
from rest_framework.response import Response
from rest_framework.views import APIView

from . import services
from .serializers import EmergencyContactInputSerializer, EmergencyContactSerializer, ProfileInputSerializer, ProfileSerializer


def _translate(error):
    if isinstance(error, DjangoPermissionDenied):
        return PermissionDenied(str(error))
    if isinstance(error, ObjectDoesNotExist):
        return NotFound(str(error) or "غير موجود.")
    if isinstance(error, DjangoValidationError):
        return ValidationError(error.message_dict if hasattr(error, "error_dict") else {"detail": error.messages})
    return error


class ProfileAPIView(APIView):
    def handle_exception(self, exc):
        return super().handle_exception(_translate(exc))


HIDE = {"personal": ("gender", "gender_label", "marital_status", "marital_status_label", "nationality"), "address": ("address",), "emergency": ("emergency_contacts",)}


def _payload(user, sections, own=False):
    """sections: لكل قسم edit / request / partial / view / hidden. المخفي (قسماً أو حقلاً) لا تُرسل قيمه أصلاً."""
    from apps.hr import policy

    item = services.profile_of(user)
    data = ProfileSerializer(item).data if item is not None else None
    field_modes = {}
    if own:
        cache = policy.snapshot(user)
        field_modes = {f"{key}.{field}": policy.field_mode(key, field, cache) for key in ("personal", "address", "contact")
                       for field in policy.SECTIONS[key][1]}
    if data is not None:
        for section, keys in HIDE.items():
            if sections.get(section) == "hidden":
                for key in keys:
                    data.pop(key, None)
        for name, mode in field_modes.items():
            if mode != "hidden":
                continue
            section, field = name.split(".", 1)
            if section == "personal":
                data.pop(field, None)
                data.pop(f"{field}_label", None)
            elif isinstance(data.get("address"), dict):
                data["address"].pop(field, None)
    # معلومات التواصل: من الحساب نفسه، لا تُرسل إن أخفتها السياسة (قسماً أو حقلاً)
    from . import contact

    info = None
    if sections.get("contact") != "hidden":
        info = {field: value for field, value in contact.current(user).items() if field_modes.get(f"contact.{field}") != "hidden"}
    return {"profile": data, "contact": info, "sections": sections, "field_modes": field_modes,
            "can_edit": any(value in ("edit", "request", "partial") for value in sections.values())}


class ProfileView(ProfileAPIView):
    def get(self, request, user_id=None):
        user, sections = services.person_for(request.user, user_id)
        return Response(_payload(user, sections, own=user_id is None))

    def put(self, request, user_id=None):
        user, sections = services.person_for(request.user, user_id)
        if not any(value in ("edit", "request", "partial") for value in sections.values()):
            raise PermissionDenied("لا تملك تعديل أي قسم من هذا الملف.")
        data = ProfileInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        values = dict(data.validated_data)
        address = values.pop("address", None)
        contact_values = values.pop("contact", None)
        if values or address is not None:
            services.save_profile(actor=request.user, user=user, profile=values, address=address, request=request)
        if contact_values:
            services.save_contact_info(actor=request.user, user=user, values=contact_values, request=request)
        return Response(_payload(user, sections, own=user_id is None))


class ContactsView(ProfileAPIView):
    def post(self, request, user_id=None):
        user, _ = services.person_for(request.user, user_id)
        data = EmergencyContactInputSerializer(data=request.data)
        data.is_valid(raise_exception=True)
        contact = services.save_contact(actor=request.user, user=user, request=request, **data.validated_data)
        return Response(EmergencyContactSerializer(contact).data, status=status.HTTP_201_CREATED)


class ContactView(ProfileAPIView):
    def patch(self, request, contact_id, user_id=None):
        user, _ = services.person_for(request.user, user_id)
        data = EmergencyContactInputSerializer(data=request.data, partial=True)
        data.is_valid(raise_exception=True)
        contact = services.save_contact(actor=request.user, user=user, contact_id=contact_id, request=request,
                                        **data.validated_data)
        return Response(EmergencyContactSerializer(contact).data)
