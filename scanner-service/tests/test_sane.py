"""موصل SANE (لينكس) بمحاكاة الأمر scanimage — بلا سكنر حقيقي، وتعمل على أي نظام.

تشغيل:  python -m unittest discover -s tests -t .   (من مجلد scanner-service)
"""

import os
import re
import subprocess
import unittest
from unittest import mock

from asbat_scanner.connectors import base, sane
from asbat_scanner.connectors.base import ScanError, ScanSettings

JPEG_PAGE = b"\xff\xd8\xff\xe0fake-jpeg"
PIXMA = "pixma:04A91234_5E6F7A"
AIRSCAN = "airscan:e0:Canon G3070 (USB)"

LIST = f"{PIXMA}\tCANON\tCanon PIXMA G3070\tmulti-function peripheral\n{AIRSCAN}\tCanon\tG3070 series\teSCL network scanner\n"

PIXMA_OPTIONS = f"""
All options specific to device `{PIXMA}':
  Scan mode:
    --resolution auto||75|150|300|600|1200dpi [75]
        Sets the resolution of the scanned image.
    --mode auto|Color|Gray|Lineart [Color]
        Selects the scan mode (e.g., lineart, monochrome, or color).
    --source Flatbed|Automatic Document Feeder|ADF Duplex [Flatbed]
        Selects the scan source (such as a document-feeder).
  Gamma:
    --gamma 0.299998..5 [2.2] [inactive]
  Geometry:
    -l auto|0..216.07mm [0]
    -t auto|0..297.18mm [0]
    -x auto|0..216.07mm [216.07]
    -y auto|0..297.18mm [297.18]
"""

RANGE_OPTIONS = f"""
All options specific to device `{AIRSCAN}':
  Standard:
    --resolution 50..1200dpi (in steps of 1) [300]
    --mode Color|Gray [Color]
  Geometry:
    -x 0..215.9mm [215.9]
    -y 0..355.6mm [355.6]
"""


def done(stdout="", stderr="", code=0):
    return subprocess.CompletedProcess([], code, stdout, stderr)


class FakeScanimage:
    """يحاكي scanimage: يسجل كل استدعاء، ويرد بحسب الوسائط."""

    def __init__(self, options=PIXMA_OPTIONS, scan=None):
        self.calls = []
        self.options = options
        self.scan = scan or (lambda args: done(JPEG_PAGE, b""))

    def __call__(self, command, **kwargs):
        self.calls.append((command, kwargs))
        args = command[1:]
        if args[:1] == ["-f"]:
            return done(LIST)
        if "-A" in args:
            return done(self.options)
        return self.scan(args)


class SaneTests(unittest.TestCase):

    def setUp(self):
        self.connector = sane.SaneConnector()
        patcher = mock.patch.object(sane.shutil, "which", return_value="/usr/bin/scanimage")
        patcher.start()
        self.addCleanup(patcher.stop)

    def use(self, fake):
        patcher = mock.patch.object(sane.subprocess, "run", fake)
        patcher.start()
        self.addCleanup(patcher.stop)
        return fake

    def settings(self, **change):
        values = {"dpi": 300, "color": "gray", "paper": "A4", "source": "flatbed", "duplex": False}  # 200 لا يعلنها هذا الجهاز
        values.update(change)
        return ScanSettings.checked(values, self.connector.capabilities(f"sane:{PIXMA}"))

    # --- الأجهزة والإمكانات ---
    def test_devices_are_listed_with_the_sane_prefix(self):
        self.use(FakeScanimage())
        devices = self.connector.devices()
        self.assertEqual([device.id for device in devices], [f"sane:{PIXMA}", f"sane:{AIRSCAN}"])
        self.assertEqual(devices[0].name, "CANON Canon PIXMA G3070")
        self.assertEqual(devices[0].connector, "sane")

    def test_capabilities_from_a_pixma_device(self):
        self.use(FakeScanimage())
        caps = self.connector.capabilities(f"sane:{PIXMA}")
        self.assertEqual(caps.resolutions, [150, 300, 600])
        self.assertEqual(caps.colors, ["color", "gray", "bw"])
        self.assertEqual(caps.papers, ["A4", "Letter", "A5", "auto"])  # Legal وA3 أطول من 297 مم
        self.assertTrue(caps.flatbed and caps.adf and caps.duplex)

    def test_capabilities_from_a_range_and_without_a_source_option(self):
        self.use(FakeScanimage(options=RANGE_OPTIONS))
        caps = self.connector.capabilities(f"sane:{AIRSCAN}")
        self.assertEqual(caps.resolutions, list(sane.STANDARD_DPI))
        self.assertEqual(caps.colors, ["color", "gray"])
        self.assertIn("Legal", caps.papers)
        self.assertTrue(caps.flatbed)
        self.assertFalse(caps.adf or caps.duplex)

    def test_options_are_read_once_and_cached(self):
        fake = self.use(FakeScanimage())
        self.connector.capabilities(f"sane:{PIXMA}")
        self.connector.capabilities(f"sane:{PIXMA}")
        self.assertEqual(sum(1 for command, _ in fake.calls if "-A" in command), 1)

    # --- الأمان: ما يصل إلى الأمر ---
    def test_unknown_or_option_like_devices_never_reach_the_command(self):
        fake = self.use(FakeScanimage())
        for device in ("sane:--help", "sane:-d", "sane:pixma:not-listed", "sane:", "wia:x", "sane:;rm -rf ~"):
            with self.assertRaises(ScanError) as caught:
                self.connector.capabilities(device)
            self.assertEqual(caught.exception.code, base.NO_DEVICE)
        self.assertFalse([command for command, _ in fake.calls if "-A" in command])

    def test_the_command_is_a_list_without_shell_and_uses_device_values_only(self):
        fake = self.use(FakeScanimage())
        self.connector.scan(f"sane:{PIXMA}", self.settings(color="bw", dpi=300))
        command, kwargs = fake.calls[-1]
        self.assertNotIn("shell", kwargs)
        self.assertEqual(kwargs["env"]["LC_ALL"], "C")
        self.assertEqual(command, ["/usr/bin/scanimage", "-d", PIXMA, "--format=jpeg", "--resolution", "300", "--mode", "Lineart",
                                   "--source", "Flatbed", "-l", "0", "-t", "0", "-x", "210", "-y", "297"])

    def test_settings_the_device_did_not_offer_are_refused_before_any_scan(self):
        fake = self.use(FakeScanimage())
        caps = self.connector.capabilities(f"sane:{PIXMA}")
        for raw in ({"dpi": 1200}, {"dpi": "300; reboot"}, {"color": "Color"}, {"paper": "A3"}, {"source": "usb"},
                    {"mode": "--help"}, {"duplex": True}):
            with self.assertRaises(ScanError) as caught:
                ScanSettings.checked(raw, caps)
            self.assertEqual(caught.exception.code, base.UNSUPPORTED, raw)
        self.assertFalse([command for command, _ in fake.calls if "--format=jpeg" in command])

    def test_auto_paper_sends_no_geometry(self):
        fake = self.use(FakeScanimage())
        self.connector.scan(f"sane:{PIXMA}", self.settings(paper="auto"))
        self.assertNotIn("-x", fake.calls[-1][0])

    # --- المسح ---
    def test_flatbed_returns_one_jpeg_page(self):
        self.use(FakeScanimage())
        self.assertEqual(self.connector.scan(f"sane:{PIXMA}", self.settings()), [JPEG_PAGE])

    def test_feeder_collects_every_page_in_order_and_cleans_up(self):
        seen = {}

        def batch(args):
            pattern = next(arg for arg in args if arg.startswith("--batch=")).split("=", 1)[1]
            seen["folder"] = os.path.dirname(pattern)
            seen["source"] = args[args.index("--source") + 1]
            for number in (2, 1, 3):
                with open(pattern % number, "wb") as handle:
                    handle.write(JPEG_PAGE + bytes([number]))
            return done("", "Batch terminated, 3 pages scanned\n")

        self.use(FakeScanimage(scan=batch))
        pages = self.connector.scan(f"sane:{PIXMA}", self.settings(source="adf", duplex=True))
        self.assertEqual([page[-1] for page in pages], [1, 2, 3])
        self.assertEqual(seen["source"], "ADF Duplex")
        self.assertFalse(os.path.exists(seen["folder"]))  # لا تبقى صفحات مكشوفة على القرص

    def test_feeder_without_paper_and_a_jam_keep_clear_codes(self):
        self.use(FakeScanimage(scan=lambda args: done("", "scanimage: sane_start: Document feeder out of documents\n", 7)))
        with self.assertRaises(ScanError) as caught:
            self.connector.scan(f"sane:{PIXMA}", self.settings(source="adf"))
        self.assertEqual(caught.exception.code, base.NO_PAPER)

        def jam(args):
            pattern = next(arg for arg in args if arg.startswith("--batch=")).split("=", 1)[1]
            for number in (1, 2):
                with open(pattern % number, "wb") as handle:
                    handle.write(JPEG_PAGE)
            return done("", "scanimage: sane_read: Document feeder jammed\n", 1)

        self.use(FakeScanimage(scan=jam))
        with self.assertRaises(ScanError) as caught:
            self.connector.scan(f"sane:{PIXMA}", self.settings(source="adf"))
        self.assertEqual((caught.exception.code, len(caught.exception.pages)), (base.PAPER_JAM, 2))

    def test_device_errors_map_to_the_unified_codes(self):
        cases = {
            "scanimage: open of device pixma:x failed: Invalid argument": base.NO_DEVICE,
            "scanimage: sane_start: Device busy": base.BUSY,
            "scanimage: sane_read: Error during device I/O": base.OFFLINE,
            "scanimage: --format: unknown format": base.UNSUPPORTED,
            "something unexpected": base.SCAN_FAILED,
        }
        for message, code in cases.items():
            self.assertEqual(sane._error_code(message), code, message)
        self.use(FakeScanimage(scan=lambda args: done(b"", b"scanimage: sane_start: Device busy\n", 1)))
        with self.assertRaises(ScanError) as caught:
            self.connector.scan(f"sane:{PIXMA}", self.settings())
        self.assertEqual(caught.exception.code, base.BUSY)

    def test_output_that_is_not_jpeg_is_refused(self):
        self.use(FakeScanimage(scan=lambda args: done(b"P6\n1 1\n255\nxxx", b"", 0)))
        with self.assertRaises(ScanError) as caught:
            self.connector.scan(f"sane:{PIXMA}", self.settings())
        self.assertEqual(caught.exception.code, base.SCAN_FAILED)

    def test_a_hung_scanner_times_out_cleanly(self):
        def hang(args):
            raise subprocess.TimeoutExpired(args, 1)

        self.use(FakeScanimage(scan=hang))
        with self.assertRaises(ScanError) as caught:
            self.connector.scan(f"sane:{PIXMA}", self.settings())
        self.assertEqual(caught.exception.code, base.SCAN_FAILED)
        self.assertTrue(self.connector._lock.acquire(blocking=False))  # القفل تحرر
        self.connector._lock.release()

    def test_without_scanimage_the_connector_is_unavailable(self):
        with mock.patch.object(sane.shutil, "which", return_value=None):
            self.assertFalse(self.connector.available())
            with self.assertRaises(ScanError):
                self.connector.devices()

    def test_the_registry_picks_the_connector_of_the_platform(self):
        from asbat_scanner import connectors

        with mock.patch.object(connectors.sys, "platform", "linux"):
            self.assertEqual(list(connectors.make_registry(False)), ["sane"])
            self.assertEqual(list(connectors.make_registry(True)), ["mock", "sane"])
        with mock.patch.object(connectors.sys, "platform", "win32"):
            self.assertEqual(list(connectors.make_registry(False)), ["wia"])

    def test_parser_ignores_inactive_options_and_units(self):
        options = sane.parse_options(PIXMA_OPTIONS)
        self.assertEqual(options["--gamma"][1], False)
        self.assertEqual(options["-x"][0][:3], ("range", 0.0, 216.07))
        self.assertEqual(options["--source"][0], ["Flatbed", "Automatic Document Feeder", "ADF Duplex"])
        self.assertTrue(all(re.fullmatch(r"\d+", value) for value in options["--resolution"][0]))


if __name__ == "__main__":
    unittest.main()
