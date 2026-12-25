#!/usr/bin/env python3
"""把可执行文件打成单文件 ZIP（deflate / zopfli），用于 FC 内联代码包。

terraform provider 单条 gRPC 消息上限 4 MiB；默认 zip -9 的 base64 约 4.27 MB 会超限。
zopfli 生成的仍是标准 deflate 流（method 8），base64 约 4.11 MB，FC 解压无差异。
"""

import base64
import binascii
import os
import struct
import sys
import time

import zopfli.zlib

# terraform provider gRPC 单条消息 4 MiB；留 32 KiB 给 tfvars 其余字段与 protobuf 开销。
BASE64_LIMIT = 4 * 1024 * 1024 - 32 * 1024


def build_zip(src: str, out: str) -> tuple[int, int]:
    data = open(src, "rb").read()
    name = os.path.basename(src).encode("utf-8")
    z = zopfli.zlib.compress(data)
    raw = z[2:-4]  # 去掉 zlib 头与 adler32，得到 ZIP 需要的 raw deflate 流
    crc = binascii.crc32(data) & 0xFFFFFFFF
    now = time.localtime()
    dos_date = ((now.tm_year - 1980) << 9) | (now.tm_mon << 5) | now.tm_mday
    dos_time = (now.tm_hour << 11) | (now.tm_min << 5) | (now.tm_sec // 2)
    mode = os.stat(src).st_mode & 0o777
    local = struct.pack(
        "<IHHHHHIIIHH",
        0x04034B50,
        20,
        0,
        8,
        dos_time,
        dos_date,
        crc,
        len(raw),
        len(data),
        len(name),
        0,
    ) + name + raw
    central = struct.pack(
        "<IHHHHHHIIIHHHHHII",
        0x02014B50,
        (3 << 8) | 20,
        20,
        0,
        8,
        dos_time,
        dos_date,
        crc,
        len(raw),
        len(data),
        len(name),
        0,
        0,
        0,
        0,
        (0o100000 | mode) << 16,
        0,
    ) + name
    eocd = struct.pack("<IHHHHIIH", 0x06054B50, 0, 0, 1, 1, len(central), len(local), 0)
    payload = local + central + eocd
    with open(out, "wb") as f:
        f.write(payload)
    b64_len = len(base64.b64encode(payload))
    return len(payload), b64_len


def main() -> int:
    if len(sys.argv) != 3:
        print(f"用法: {sys.argv[0]} <输入文件> <输出 zip>", file=sys.stderr)
        return 2
    src, out = sys.argv[1], sys.argv[2]
    zip_size, b64_len = build_zip(src, out)
    print(f"{out}: {zip_size} bytes, base64 {b64_len} bytes")
    if b64_len > BASE64_LIMIT:
        print(
            f"✗ base64 {b64_len} 超过内联上限 {BASE64_LIMIT}（terraform gRPC 4 MiB）",
            file=sys.stderr,
        )
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
