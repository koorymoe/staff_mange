from django.contrib import admin

from .models import (
    AdministrativeDivision,
    AdministrativeDivisionType,
    Continent,
    Country,
    CountryAdministrativeLevel,
    Locality,
)

TIMESTAMPS = ("created_at", "updated_at")
NAMES = ("name_ar", "name_en", "code")


@admin.register(Continent)
class ContinentAdmin(admin.ModelAdmin):
    list_display = (*NAMES, "is_active")
    list_editable = ("is_active",)
    list_filter = ("is_active",)
    search_fields = NAMES
    readonly_fields = TIMESTAMPS


@admin.register(Country)
class CountryAdmin(admin.ModelAdmin):
    list_display = (*NAMES, "continent", "is_active")
    list_editable = ("is_active",)
    list_filter = ("continent", "is_active")
    list_select_related = ("continent",)
    search_fields = NAMES
    autocomplete_fields = ("continent",)
    readonly_fields = TIMESTAMPS


@admin.register(AdministrativeDivisionType)
class AdministrativeDivisionTypeAdmin(admin.ModelAdmin):
    list_display = (*NAMES, "is_active")
    list_editable = ("is_active",)
    list_filter = ("is_active",)
    search_fields = NAMES
    readonly_fields = TIMESTAMPS


@admin.register(CountryAdministrativeLevel)
class CountryAdministrativeLevelAdmin(admin.ModelAdmin):
    list_display = ("country", "depth", "division_type")
    list_filter = ("country",)
    list_select_related = ("country", "division_type")
    search_fields = ("country__name_ar", "country__name_en", "division_type__name_ar", "division_type__name_en")
    autocomplete_fields = ("country", "division_type")
    readonly_fields = TIMESTAMPS


@admin.register(AdministrativeDivision)
class AdministrativeDivisionAdmin(admin.ModelAdmin):
    list_display = (*NAMES, "country", "division_type", "parent", "is_active")
    list_filter = ("country", "division_type", "is_active")
    list_select_related = ("country", "division_type", "parent")
    search_fields = NAMES
    autocomplete_fields = ("country", "parent", "division_type")
    readonly_fields = TIMESTAMPS


@admin.register(Locality)
class LocalityAdmin(admin.ModelAdmin):
    list_display = (*NAMES, "administrative_division", "is_active")
    list_filter = ("administrative_division__country", "is_active")
    list_select_related = ("administrative_division",)
    search_fields = NAMES
    autocomplete_fields = ("administrative_division",)
    readonly_fields = TIMESTAMPS
