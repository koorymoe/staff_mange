from apps.geo.models import AdministrativeDivision, AdministrativeDivisionType, Continent, Country, Locality


def names(name):
    return {"name_ar": name, "name_en": name}


def continent(code, name):
    return Continent.objects.create(code=code, **names(name))


def country(of, code, name):
    return Country.objects.create(continent=of, code=code, **names(name))


def division_type(code, name):
    return AdministrativeDivisionType.objects.create(code=code, **names(name))


def division(of, code, name, parent=None, kind=None):
    return AdministrativeDivision.objects.create(
        country=of, parent=parent, division_type=kind, code=code, **names(name)
    )


def locality(of, code, name):
    return Locality.objects.create(administrative_division=of, code=code, **names(name))
