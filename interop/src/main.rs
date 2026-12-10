use std::{error::Error, io::Read};

use wal_rs::{AppendOutcome, Writer, WriterOptions};

fn main() -> Result<(), Box<dyn Error>> {
    let mut args = std::env::args_os().skip(1);
    let action = args.next().ok_or("missing action")?;
    let dir = args.next().ok_or("missing WAL directory")?;
    let mut writer = Writer::open_with_options(
        dir,
        WriterOptions {
            max_segment_bytes: 32,
            ..WriterOptions::default()
        },
    )?;

    match action.to_str().ok_or("invalid action")? {
        "seed" => {
            for payload in [b"rust-a".as_slice(), b"\x00\xff", b"rust-c"] {
                append(&mut writer, payload)?;
            }
            if !matches!(writer.sync()?, AppendOutcome::Durable) {
                return Err("expected a durable commit".into());
            }
            append(&mut writer, b"pending")?;
        }
        "append" => {
            append(&mut writer, b"rust-tail")?;
            if !matches!(writer.sync()?, AppendOutcome::Durable) {
                return Err("expected a durable commit".into());
            }
        }
        "read" => {
            for frame in writer.replay() {
                let frame = frame?;
                print!("{}:", frame.sequence_id);
                for byte in frame.payload {
                    print!("{byte:02x}");
                }
                println!();
            }
        }
        "hold" => {
            println!("ready");
            std::io::stdin().read(&mut [0])?;
        }
        _ => return Err("unknown action".into()),
    }
    Ok(())
}

fn append(writer: &mut Writer, payload: &[u8]) -> Result<(), Box<dyn Error>> {
    if !matches!(
        writer.append(payload.to_vec())?,
        AppendOutcome::WrittenNotSynced
    ) {
        return Err("expected a pending append".into());
    }
    Ok(())
}
