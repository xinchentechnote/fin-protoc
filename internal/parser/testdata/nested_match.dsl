// Both levels use Body. The generated test must construct two distinct
// values and set each discriminator to the corresponding branch key.
packet NestedTrade {
    u32 Price,
}

packet NestedGroup {
    u16 Code,
    match Code as Body {
        7: NestedTrade,
    },
}

root packet NestedFrame {
    u16 Kind,
    match Kind as Body {
        5: NestedGroup,
    },
}
