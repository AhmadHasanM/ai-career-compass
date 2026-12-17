"""Perlindungan SSRF di level koneksi.

URL dari user tidak boleh membuat ai-service menghubungi jaringan internal. Validasi nama host saja tidak
cukup (DNS rebinding, redirect, alamat IPv4-mapped), jadi resolusi DNS dan pemeriksaan IP dilakukan tepat
sebelum socket dibuka, lalu koneksi memakai IP yang sudah diperiksa itu. TLS tetap memverifikasi sertifikat
terhadap nama host aslinya (httpcore memakai host origin sebagai SNI).
"""

import ipaddress
import socket
import typing

import anyio
import httpcore
import httpx
from httpcore._backends.auto import AutoBackend


class BlockedAddressError(httpcore.ConnectError):
    """Host mengarah ke alamat non-publik."""


def is_public_ip(raw: str) -> bool:
    """True hanya untuk alamat unicast global. Alamat IPv4 yang dibungkus IPv6 diperiksa versi IPv4-nya."""
    try:
        ip = ipaddress.ip_address(raw.split("%", 1)[0])
    except ValueError:
        return False
    if isinstance(ip, ipaddress.IPv6Address):
        mapped = ip.ipv4_mapped or ip.sixtofour
        if mapped is not None:
            ip = mapped
        elif ip.teredo is not None:
            return False
    return ip.is_global and not ip.is_multicast


class GuardedBackend(httpcore.AsyncNetworkBackend):
    """Network backend httpcore yang hanya mau tersambung ke IP publik."""

    def __init__(self) -> None:
        self._inner = AutoBackend()

    async def resolve(self, host: str, port: int) -> list[str]:
        try:
            infos = await anyio.getaddrinfo(host, port, type=socket.SOCK_STREAM)
        except OSError as e:
            raise httpcore.ConnectError(f"host tidak dikenal: {host}") from e
        addrs = list(dict.fromkeys(str(info[4][0]) for info in infos))
        if not addrs:
            raise httpcore.ConnectError(f"host tidak dikenal: {host}")
        # Tolak jika ada satu saja alamat non-publik: host campuran adalah tanda rebinding.
        if not all(is_public_ip(a) for a in addrs):
            raise BlockedAddressError(f"host {host} mengarah ke alamat non-publik")
        return addrs

    async def connect_tcp(
        self,
        host: str,
        port: int,
        timeout: float | None = None,
        local_address: str | None = None,
        socket_options: typing.Iterable[httpcore.SOCKET_OPTION] | None = None,
    ) -> httpcore.AsyncNetworkStream:
        last: Exception | None = None
        for addr in await self.resolve(host, port):
            try:
                return await self._inner.connect_tcp(addr, port, timeout, local_address, socket_options)
            except httpcore.ConnectError as e:
                last = e
        raise last or httpcore.ConnectError(f"gagal tersambung ke {host}")

    async def connect_unix_socket(self, path: str, timeout: float | None = None, socket_options=None):
        raise BlockedAddressError("unix socket tidak diizinkan")

    async def sleep(self, seconds: float) -> None:
        await self._inner.sleep(seconds)


def guarded_client(timeout: float, user_agent: str) -> httpx.AsyncClient:
    """Client httpx yang semua koneksinya lewat GuardedBackend. Proxy dari environment diabaikan
    (trust_env=False) agar pemeriksaan IP tidak dilewati, dan redirect diikuti manual oleh pemanggil."""
    transport = httpx.AsyncHTTPTransport(trust_env=False)
    transport._pool = httpcore.AsyncConnectionPool(
        ssl_context=httpx.create_ssl_context(),
        network_backend=GuardedBackend(),
        max_connections=10,
        keepalive_expiry=5.0,
    )
    return httpx.AsyncClient(
        transport=transport,
        timeout=timeout,
        follow_redirects=False,
        trust_env=False,
        headers={"User-Agent": user_agent, "Accept": "text/html,application/xhtml+xml"},
    )
