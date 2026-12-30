#include "example.h"
#include <assert.h>
#include <string.h>

int main(void) {
    const char wire[] = "A   0007B   ";
    const example_example msg = {FC_STR("A"), FC_STR("7"), FC_STR("B")};
    fc_buffer buf;
    fc_buffer_init(&buf, 0);
    assert(example_example_encode(&msg, &buf));
    assert(buf.len == sizeof(wire) - 1);
    assert(memcmp(buf.data, wire, buf.len) == 0);
    fc_buffer_free(&buf);

    fc_reader reader;
    fc_reader_init(&reader, (const uint8_t *)wire, sizeof(wire) - 1, 0);
    example_example decoded;
    assert(example_example_decode(&reader, &decoded));
    assert(example_example_eql(&msg, &decoded));
    example_example_free(&decoded);
    return 0;
}
