# Memo — Graph view

> Status: **dikonfirmasi owner 30 Nov 2026** (jawaban: node & lokasi configurable).
> Melanjutkan [requirements.md](requirements.md) (keputusan 1: graph view kandidat v2).

## Tujuan

Owner jarang mengedit di Memo; Memo lebih banyak dipakai untuk **membaca dan
menjelajah** vault. Graph view menampilkan catatan sebagai titik dan
`[[link]]` sebagai garis, supaya terlihat catatan mana yang saling terhubung,
mana yang jadi pusat, dan mana yang yatim, lalu bisa langsung membuka catatan
dari situ. Digambar native (MyGo `ui.Painter`), tanpa webview.

## Di luar scope

- Graph 3D, animasi fisika yang berjalan terus tanpa henti.
- Mengedit dari graph (membuat link dengan drag antar node, rename di graph).
- Menyimpan posisi node ke file atau ke vault (MEMO-002 tetap berlaku).
- Grup warna kustom per query/tag ala Obsidian (kandidat berikutnya).
- Canvas/whiteboard.

## Aktor dan alur

1. Owner menekan tombol graph di title bar atau `Ctrl/Cmd+G` → area tengah
   menampilkan graph (seperti tab khusus); tombol yang sama/`Esc` kembali ke
   catatan.
2. Graph mulai dari **global** (seluruh vault). Toggle **Local** menampilkan
   catatan aktif + tetangganya sampai kedalaman 1–3.
3. Layout force-directed dihitung di background, node bergerak lalu tenang
   (berhenti sendiri).
4. Scroll = zoom, drag latar = geser, drag node = pindahkan node itu.
5. Hover node → node itu dan tetangganya menyala, sisanya redup; nama
   tampil.
6. Klik node → catatan terbuka (mode preview) dan graph tertutup.
7. Kolom filter: ketik nama → hanya node yang cocok (dan garis di antaranya)
   yang tetap terang.

## Contoh konkret

| Situasi | Hasil |
|---|---|
| Vault 3 catatan, A→B, B→C | 3 node, 2 garis; B paling besar (derajat 2) |
| A link ke B dua kali, B link balik ke A | satu garis A–B (tidak dobel) |
| Catatan tanpa link masuk/keluar | node yatim tampil (bisa disembunyikan, lihat keputusan) |
| `[[Ide Baru]]` belum ada filenya | node "hantu" redup (lihat keputusan) |
| Catatan diubah/rename/hapus saat graph terbuka | graph ikut berubah tanpa reset posisi node lain |
| Vault 5.000 catatan | graph muncul, UI tetap responsif; layout boleh butuh beberapa detik |
| Local depth 1 di catatan Home | Home + catatan yang ia link + yang link ke Home |

## Aturan

GRAPH-001 s/d GRAPH-007 di [invariants.md](invariants.md).

## Keputusan (owner, 30 Nov 2026)

1. Node: **catatan** (selalu), **hantu** (link ke catatan yang belum ada,
   redup) dan **tag** (node `#tag` tersambung ke catatan yang memakainya).
   Hantu dan tag masing-masing **bisa dinyalakan/dimatikan**, default nyala.
   Gambar tidak jadi node.
2. Catatan yatim: default **tampil**, toggle "Tampilkan yatim".
3. Lokasi configurable: graph penuh di area tengah (`Ctrl/Cmd+G`) selalu
   tersedia; **graph lokal mini di panel kanan** bisa dinyalakan/dimatikan,
   default nyala.
4. Ukuran node mengikuti jumlah link (derajat); satu warna aksen, catatan
   aktif disorot, tag dan hantu berwarna beda. Warna per folder ditunda.
5. Pengaturan graph (toggle di atas + kedalaman local graph) ada di panel ⚙
   dalam graph dan disimpan di setting Memo, bukan di vault.

## Keputusan terbuka

Tidak ada. Hal baru yang tidak diputuskan: tanya owner.
