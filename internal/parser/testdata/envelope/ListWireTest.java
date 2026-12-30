package com.test.envelope;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import java.util.Arrays;
import org.junit.Test;
import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertEquals;

public class ListWireTest {
    @Test
    public void listBytes() {
        byte[] wire = {6, 0, 2, 0, 2, 1, 4, 3};
        ListBlock msg = new ListBlock();
        msg.setPayload(Arrays.asList((short) 0x0102, (short) 0x0304));
        ByteBuf buf = Unpooled.buffer();
        try {
            msg.encode(buf);
            byte[] bytes = new byte[buf.readableBytes()];
            buf.getBytes(0, bytes);
            assertArrayEquals(wire, bytes);
            ListBlock decoded = new ListBlock();
            decoded.decode(buf);
            assertEquals(6, decoded.getLength());
            assertEquals(msg.getPayload(), decoded.getPayload());
        } finally {
            buf.release();
        }
    }
}
