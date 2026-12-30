#include "envelope.h"
#include <assert.h>
#include <string.h>

static void check_trade(uint8_t kind) {
    const uint8_t wire[] = {4, 0, kind, 4, 3, 2, 1};
    const envelope_envelope msg = {
        .kind = kind,
        .body_tag = ENVELOPE_BODY_TRADE,
        .body.trade = {.price = 0x01020304},
    };
    fc_buffer buf;
    fc_buffer_init(&buf, 1);
    assert(envelope_envelope_encode(&msg, &buf));
    assert(buf.len == sizeof(wire));
    assert(memcmp(buf.data, wire, buf.len) == 0);
    fc_buffer_free(&buf);

    fc_reader reader;
    fc_reader_init(&reader, wire, sizeof(wire), 1);
    envelope_envelope decoded;
    assert(envelope_envelope_decode(&reader, &decoded));
    assert(decoded.length == 4 && decoded.kind == kind);
    assert(decoded.body_tag == ENVELOPE_BODY_TRADE);
    assert(decoded.body.trade.price == msg.body.trade.price);
    envelope_envelope_free(&decoded);
}

int main(void) {
    check_trade(10);
    check_trade(42);
    return 0;
}
