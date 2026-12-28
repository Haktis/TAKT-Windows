"""Test one real piece transfer between two loopback-only peers using the release tools."""
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
import time

import libtorrent as lt

runtime = Path(sys.argv[1]).resolve() / "runtime"
worker = runpy.run_path(str(runtime / "sampler/peer-sampler"))
local = dict(listen_interfaces="127.0.0.1:0", enable_upnp=False, enable_natpmp=False,
             enable_lsd=False, enable_dht=False, enable_ip_notifier=False)

with tempfile.TemporaryDirectory() as tmp:
    path = Path(tmp)
    movie = path / "Sample 01.mkv"
    subprocess.run([runtime / "media/ffmpeg.exe", "-nostdin", "-v", "error",
                    "-f", "lavfi", "-i", "testsrc2=s=320x180:r=24:duration=5",
                    "-f", "lavfi", "-i", "anullsrc=d=5", "-c:v", "mpeg4",
                    "-c:a", "aac", "-metadata:s:a:0", "language=eng", movie],
                   check=True, timeout=20)
    files = lt.file_storage()
    files.add_file(movie.name, movie.stat().st_size)
    template = lt.create_torrent(files, 65536, lt.create_torrent.v1_only)
    lt.set_piece_hashes(template, tmp)
    source = lt.add_torrent_params()
    source.ti = lt.torrent_info(template.generate())
    source.save_path = tmp
    seed = lt.session(local)
    handle = seed.add_torrent(source)
    end = time.monotonic() + 10
    while not handle.status().is_seeding:
        if time.monotonic() > end:
            raise TimeoutError("Local seed unavailable")
        time.sleep(0.1)

    def attach(session, root, job):
        peer = worker["add"](session, root, job)
        peer.connect_peer(("127.0.0.1", seed.listen_port()))
        return peer

    sample = worker["sample"]
    sample.__globals__["add"] = attach
    sampler = lt.session(dict(worker["settings"](), **local))
    job = {"hash": str(source.ti.info_hashes().v1), "file": 1, "speed": True}
    row, = sample(sampler, path / "sample", [job], lambda: False)
    assert row["metadata"] and row["bytes"] > 0 and row["millis"] > 0
    assert row["files"][0]["length"] == movie.stat().st_size
    streams = row["probe"]["streams"]
    assert streams[0]["width"] == 320 and streams[1]["tags"]["language"] == "eng"
    print("Loopback torrent, speed measurement and simultaneous track probe passed")
    seed.remove_torrent(handle)
    del handle, seed, sampler
