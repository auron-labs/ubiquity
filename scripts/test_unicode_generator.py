import unittest

from generate_unicode import decode_literal, int_array, string_value


class UnicodeGeneratorTest(unittest.TestCase):
    def test_ocaml_byte_literals(self):
        self.assertEqual(
            decode_literal(r"\000\255\x80\n\t\\\"é"), b'\x00\xff\x80\n\t\\"\xc3\xa9'
        )
        self.assertEqual(decode_literal("a\\\n   b"), b"ab")

    def test_extraction_preserves_utf8_and_array_order(self):
        self.assertEqual(string_value('let table = "é\\003"', "table"), b"\xc3\xa9\x03")
        self.assertEqual(
            int_array("let table = [| 0x10; 5; (* 99 *) 0x20 |]", "table"), [16, 5, 32]
        )


if __name__ == "__main__":
    unittest.main()
