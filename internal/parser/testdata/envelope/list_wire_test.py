import unittest

from bytebuf import ByteBuf
from list_block import ListBlock


class ListWireTest(unittest.TestCase):
    def test_list_bytes(self):
        msg = ListBlock()
        msg.payload = [0x0102, 0x0304]
        buf = ByteBuf()
        msg.encode(buf)
        self.assertEqual(buf.to_bytes(), bytes([6, 0, 2, 0, 2, 1, 4, 3]))
        decoded = ListBlock()
        decoded.decode(buf)
        self.assertEqual(decoded.length, 6)
        self.assertEqual(decoded.payload, msg.payload)
