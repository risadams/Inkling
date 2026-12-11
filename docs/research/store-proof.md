# The store proof: which cipher

- Date: 2026-12-10
- Status: closes the store proof ([#19](https://github.com/risadams/Inkling/issues/19)); Adiantum chosen

## The question

[ADR 0005](../adr/0005-encrypted-store.md) encrypts each account's database through one of two file layers of the SQLite driver, `vfs/adiantum` or `vfs/xts`, and left the choice to measurement. The bar, from [the plan](../PLAN.md#the-five-proofs): the encrypted database must be within 10% of an unencrypted one on list queries, at the reference size. If the first cipher missed, the second would be tried. If both missed, the choice between slower and unencrypted would be made with the numbers in hand.

## Short answer

1. **Adiantum is within 10% of an unencrypted database on every list query, and is the cipher Inkling uses.** In the two runs of the store as it ships, the worst list query cost 1.05 times as much as unencrypted. Adiantum was already the default in `internal/store`.
2. **That holds only with a larger page cache than SQLite's default.** With 2 MB per connection, switching label went over the bar in one run of three. With 16 MB it costs the same as unencrypted. The store now sets 16 MB.
3. **XTS is not within 10%.** Launch costs 1.5 times as much as unencrypted, and scrolling 1.4 times. It is kept in the store only so that it can be measured again.
4. **Every measure is under its target with either cipher**, most of them by a factor of 50 or more. The list queries take under a millisecond, and launch 9 ms, against targets of 16 ms to 1 second.
5. **Search pays the most for encryption.** A search costs about 1.2 times as much with Adiantum and 4.3 times as much with XTS. With Adiantum that is 9–10 ms, against a target of 100 ms. Search isn't a list query, so it doesn't decide the cipher.
6. **The slowest thing measured is starring a conversation, at 35–40 ms against 50.** The screen changes first and doesn't wait for the store, but this is the first thing to make faster.

## How it was measured

`wails3 task bench` runs [`internal/bench`](../../internal/bench). It puts the reference set into databases under each cipher and under none, then times what [the performance targets](../PLAN.md#performance-targets) name. The reference set comes from `internal/accounttest`: three generated accounts, each with 100,000 headers and 10,000 bodies.

- Each measure is taken seven times, and the median is reported.
- The ciphers take turns within each round, so whatever else the machine is doing falls on all three alike.
- A measure shorter than the clock can see is run many times over and the time shared out.
- The databases are built with the schema of [#21](https://github.com/risadams/Inkling/issues/21). Each label's counts are kept as mail changes, and each label's list is one range of an index.

The list queries, the ones the bar judges, are launch, the inbox's first page, switching label, switching account and scrolling. Opening a conversation, searching and starring are measured too, but don't decide the cipher.

## The numbers

The benchmark was run five times on a Windows desktop doing other work, at below-normal priority. Each figure is a median of seven rounds.

### With the store as it ships: runs 4 and 5

| Measure | Target | None | Adiantum | XTS | Adiantum / none | XTS / none |
|---|---|---|---|---|---|---|
| Launch: open the 3 stores, read every label's count and each inbox's first page | 1 s | 9.0, 8.5 ms | 9.5, 8.6 ms | 13.6, 12.7 ms | 1.05, 1.02 | **1.50, 1.51** |
| First page of the inbox | 100 ms | 856, 833 µs | 894, 848 µs | 929, 833 µs | 1.04, 1.02 | 1.08, 1.00 |
| Switch label: its count and first page, each label in turn | 100 ms | 880, 836 µs | 866, 828 µs | 901, 827 µs | 0.98, 0.99 | 1.02, 0.99 |
| Switch account: its inbox count and first page | 100 ms | 991, 884 µs | 991, 918 µs | 1.0 ms, 892 µs | 1.00, 1.04 | 1.03, 1.01 |
| Scroll: the next page of 50, through the whole inbox | 16 ms | 923, 824 µs | 938, 854 µs | 1.2, 1.2 ms | 1.02, 1.04 | **1.34, 1.40** |
| Open a conversation | 100 ms | 93, 86 µs | 92, 84 µs | 93, 86 µs | 0.98, 0.98 | 1.00, 0.99 |
| Search, 50 conversations at most | 100 ms | 8.3, 7.7 ms | 10.4, 9.2 ms | 36.6, 32.9 ms | 1.24, 1.19 | 4.38, 4.27 |
| Star or unstar a conversation | 50 ms | 35.6, 34.9 ms | 35.2, 39.7 ms | 38.4, 42.2 ms | 0.99, 1.14 | 1.08, 1.21 |
| Putting the reference set in | | 1 m 49 s, 1 m 48 s | 1 m 55 s, 1 m 55 s | 2 m 8 s, 2 m 0 s | | |

The list queries are the first five rows. A ratio over 1.10 on a list query fails the bar; those are in bold.

### How runs 1 to 3 changed the store and the benchmark

The first three runs didn't give a clear answer, and each one led to a change.

| List query, Adiantum / none | Run 1 | Run 2 | Run 3 | Runs 4, 5 |
|---|---|---|---|---|
| Launch | 1.04 | 1.24 | 1.08 | 1.05, 1.02 |
| First page of the inbox | 1.01 | 0.99 | 0.99 | 1.04, 1.02 |
| Switch label | 1.04 | 1.08 | 1.13 | 0.98, 0.99 |
| Switch account | 1.00 | 1.03 | 1.02 | 1.00, 1.04 |
| Scroll | 1.08 | 1.02 | 0.94 | 1.02, 1.04 |

- **Launch was mismeasured in runs 1 and 2.** It closed the databases inside the timed part, before opening them again. Closing the last connection to a database folds its log into the file and deletes the log. That is file-system work whose time varies from run to run, probably because Windows scans the files as they change. It took launch to 75–110 ms and swung the ratios: XTS came out faster than an unencrypted database in run 1 and 25% slower in run 2. A launch begins from closed files, so from run 3 the closing is done before the clock starts. Launch then took 9–14 ms and the ratios held still.
- **Switching label went over in run 3, because SQLite's page cache was too small.** By default each connection keeps 2 MB of pages in memory. Switching through the labels reads about 10 MB of pages scattered across the file, so most reads missed the cache. With encryption, a page that misses has to be decrypted again. From run 4 each connection keeps 16 MB, as `store.CacheSize`. Switching label then cost the same with or without encryption, and took a third less time either way. Opening a conversation got faster too, from about 150 µs to about 90 µs.

The 16 MB is a ceiling per connection, not an allocation. In run 5 the three stores of one cipher held three connections, so their caches could take at most 48 MB. The plan allows 400 MB for Inkling with three accounts open. This SQLite runs as Go code but keeps its memory outside Go's heap, which is why the benchmark reports that ceiling and not the heap.

## What this doesn't cover

- **macOS.** Every run was on Windows. The ciphers run as Go code on both systems, so the ratios should carry over, but that is not the same as having measured. The benchmark should be run on a Mac before the 0.1.0 tag.
- **A cold disk.** The first page is read from the operating system's file cache, as it is on a machine where Inkling ran recently. Reading from a cold disk would cost the same with or without encryption, since the cipher works on what has already been read.
- **The attachment cache.** ADR 0005 encrypts it too. It isn't built yet, and its cipher is the same file layer.
- **The rest of a launch.** The launch measure covers what the store contributes: opening the three files, reading every label's counts and each inbox's first page. The webview and the window come on top of it.
