from .models import AdministrativeDivision


def upsert_administrative_division(*, country, code, name_ar, name_en, division_type=None, parent=None):
    division = AdministrativeDivision.objects.filter(country=country, parent=parent, code=code).first()
    created = division is None
    division = division or AdministrativeDivision(country=country, parent=parent, code=code)
    division.name_ar = name_ar
    division.name_en = name_en
    division.division_type = division_type
    division.full_clean()
    division.save()
    return division, created
