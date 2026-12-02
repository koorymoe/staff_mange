from django.db import connection
from django.test import TestCase
from django.test.utils import CaptureQueriesContext

from apps.organisation.models import OrganisationUnit
from apps.organisation.tests import unit

from .. import engine
from .test_engine import MOVE, VIEW_UNIT, EngineFixture


class QueryCountTests(EngineFixture, TestCase):
    """حارس الأداء: عدد أسئلة قاعدة البيانات ما يكبر ويه عدد أدوار الموظف (ماكو N+1)."""

    def give_roles(self, count):
        for i in range(count):
            place = unit(self.version, self.unit_type, f"u{count}-{i}", f"Unit {i}", f"وحدة {i}", self.college)
            self.give((MOVE, VIEW_UNIT), "SUBTREE", organisation_unit=place)

    def count_queries(self, action):
        with CaptureQueriesContext(connection) as queries:
            action()
        return len(queries)

    def test_authorize_does_not_grow_with_roles(self):
        self.give_roles(1)
        one = self.count_queries(lambda: engine.authorize(self.user, MOVE, self.college))
        self.give_roles(8)
        many = self.count_queries(lambda: engine.authorize(self.user, MOVE, self.college))
        self.assertEqual(one, many)

    def test_list_filter_does_not_grow_with_roles(self):
        units = OrganisationUnit.objects.all()
        self.give_roles(1)
        one = self.count_queries(lambda: list(engine.scope_queryset(self.user, VIEW_UNIT, units)))
        self.give_roles(8)
        many = self.count_queries(lambda: list(engine.scope_queryset(self.user, VIEW_UNIT, units)))
        self.assertEqual(one, many)
