from apps.geo.models import AdministrativeDivision, Continent, Country, Locality
from apps.institution.models import Institution, InstitutionLeadershipPosition, InstitutionType


def institution_type(code="university", name_ar="جامعة", name_en="University"):
    return InstitutionType.objects.create(code=code, name_ar=name_ar, name_en=name_en)


def position(code="president", name_ar="رئيس", name_en="President"):
    return InstitutionLeadershipPosition.objects.create(code=code, name_ar=name_ar, name_en=name_en)


def institution(kind=None, name_ar="جامعة بغداد", name_en="University of Baghdad", **fields):
    record = Institution(
        institution_type=kind or InstitutionType.objects.first() or institution_type(),
        name_ar=name_ar,
        name_en=name_en,
        **fields,
    )
    record.full_clean()
    record.save()
    return record


def geo_tree():
    asia = Continent.objects.create(code="AS", name_ar="آسيا", name_en="Asia")
    iraq = Country.objects.create(continent=asia, code="IQ", name_ar="العراق", name_en="Iraq")
    jordan = Country.objects.create(continent=asia, code="JO", name_ar="الأردن", name_en="Jordan")
    baghdad = AdministrativeDivision.objects.create(country=iraq, code="baghdad", name_ar="بغداد", name_en="Baghdad")
    karkh = AdministrativeDivision.objects.create(
        country=iraq, parent=baghdad, code="karkh", name_ar="الكرخ", name_en="Karkh"
    )
    area = Locality.objects.create(administrative_division=karkh, code="area-1", name_ar="منطقة", name_en="Area")
    return {"iraq": iraq, "jordan": jordan, "baghdad": baghdad, "karkh": karkh, "area": area}
