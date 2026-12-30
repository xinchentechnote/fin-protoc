use binary_codec::BinaryCodec;
use bytes::{Bytes, BytesMut};
use sample_binary::{
    cancel::Cancel,
    envelope::{Envelope, EnvelopeBodyEnum, EnvelopeRef},
    trade::Trade,
};

#[test]
fn envelope_wire() {
    let trade = Envelope {
        length: 4,
        kind: char::from(10),
        body: EnvelopeBodyEnum::Trade(Trade { price: 0x01020304 }),
    };
    let alias = Envelope {
        kind: char::from(42),
        ..trade.clone()
    };
    let cancel = Envelope {
        length: 1,
        kind: char::from(255),
        body: EnvelopeBodyEnum::Cancel(Cancel { code: 7 }),
    };
    let mut reused = cancel.clone();
    let cases: [(Envelope, &[u8]); 3] = [
        (trade, &[4, 0, 10, 4, 3, 2, 1]),
        (cancel, &[1, 0, 255, 7]),
        (alias, &[4, 0, 42, 4, 3, 2, 1]),
    ];
    for (msg, wire) in cases {
        let mut buf = BytesMut::new();
        msg.encode(&mut buf);
        assert_eq!(&buf[..], wire);
        let input = Bytes::copy_from_slice(wire);
        assert_eq!(Envelope::decode(&mut input.clone()).unwrap(), msg);
        Envelope::decode_into(&mut input.clone(), &mut reused).unwrap();
        assert_eq!(reused, msg);
        let borrowed = EnvelopeRef::from_slice(wire).unwrap();
        assert_eq!((borrowed.length, borrowed.kind), (msg.length, msg.kind));
    }
}
