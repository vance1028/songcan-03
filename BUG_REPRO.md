# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

跑一遍全城运力巡检，多数时候整个进程直接被 fatal error: concurrent map writes 带走，偶尔又能正常跑完，帮我定位根因。

巡检是给每个商圈起一个 goroutine 同时看，每个商圈算出自己的门店数、骑手数、余量、待派单数、超时单数，以及一条 24 格的小时曲线（每个小时一格，0 也要占一格），最后汇总成全城的数字和几张按商圈、按商圈小时归档的表。现在的表现（演示数据 5 个商圈、9 家门店、6 名骑手、18 单）：

1. songcan city：多数运行直接 fatal error: concurrent map writes，退出码 2；栈顶在 internal/sweep/sweep.go:111，是 (*Service).Run 起的那批 goroutine 里的一个；主 goroutine 停在 sync.(*WaitGroup).Wait；
2. 同一条命令连跑 30 次，28 次这样挂掉，2 次完全正常——挂不挂看运气；
3. songcan overview 一样，它要先巡检一遍全城；GET /api/report/overview 与 POST /api/sweep 也一样；
4. 没挂掉的那些运行结果也不一定对：有时报「巡检了 4 个商圈，应该是 5」，有时商圈的顺序变成 Z-03、Z-04、Z-05 开头，有时小时曲线的格数少于 120；
5. 商圈越多越容易挂：另造一个 40 个商圈的城市，几乎每次都挂；造 32 个商圈连跑 20 轮，同样几乎每次都挂；
6. 这个 fatal 拦不住：HTTP 层的 recover 装在处理请求的 goroutine 上，而且它根本不是 panic，是运行时自己决定停机；
7. 库里的数据没问题：GET /api/zones 读出 5 个商圈、GET /api/shops 读出 9 家门店、GET /api/riders 读出 6 名骑手，反复读都一样；单独读某个商圈的门店、骑手、订单也都对；
8. 队列排序、路线插入、结算这几条路都正常，只有巡检会挂；
9. 正常跑完的那一次，数字是对的：全城待派 6 单、超时 3 单、余量 13 单、紧张商圈 1 个，压力曲线 120 格、全天高峰 11 时 9 单；
10. 命令行 songcan zones / shops / riders / orders / queue / late / route / hours / cancelled / assign / sweep / settle / sheets 全部正常。

复现：调 sweep.Run("调度员甲")；商圈越多越容易挂，造一个 40 个商圈的城市几乎每次都挂。

请给出根因：说清为什么会是 concurrent map writes 而不是 panic、为什么商圈越多越容易挂、为什么小时曲线的引入让它比只汇总几个数时更容易挂、为什么偶尔又能正常跑完、为什么没挂掉的运行也可能少算商圈或把商圈顺序弄乱、为什么 HTTP 层的 recover 兜不住、为什么库里的读取、队列排序、路线插入与结算都不受影响，并指出具体是哪个文件、哪个函数、哪一行造成的。

不要改目标仓库的任何文件，只要定位与说明。

## 含 Bug 版本

- 仓库：vance1028/songcan-03
- 仓库地址：https://github.com/vance1028/songcan-03.git
- parent SHA：5e161f11d5c0e8fd6f2a9aaf219a859f57970be6

## 复现步骤

```bash
git clone -- https://github.com/vance1028/songcan-03.git bug-repro
cd bug-repro
git checkout --detach 5e161f11d5c0e8fd6f2a9aaf219a859f57970be6
go test ./internal/sweep/ -run TestSweepTally -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/sweep/ -run TestSweepTally -count=1 -v
=== RUN   TestSweepTallyOfTheWholeCity
--- PASS: TestSweepTallyOfTheWholeCity (0.00s)
=== RUN   TestSweepTallyBuildsTheHourlyCurve
fatal error: concurrent map writes

goroutine 35 [running]:
songcan/internal/sweep.(*Service).Run.func1({{0x54d14b, 0x4}, {0x54e2dc, 0x9}, 0x2, 0xc1c})
	/app/internal/sweep/sweep.go:111 +0x38d
created by songcan/internal/sweep.(*Service).Run in goroutine 33
	/app/internal/sweep/sweep.go:104 +0x24f

goroutine 1 [chan receive]:
testing.(*T).Run(0xc000142340, {0x554d95?, 0x0?}, 0x55a430)
	/usr/local/go/src/testing/testing.go:1750 +0x3ab
testing.runTests.func1(0xc000142340)
	/usr/local/go/src/testing/testing.go:2161 +0x37
testing.tRunner(0xc000142340, 0xc000155c70)
	/usr/local/go/src/testing/testing.go:1689 +0xfb
testing.runTests(0xc000128018, {0x655de0, 0xc, 0xc}, {0x1?, 0x4b348e?, 0x65a600?})
	/usr/local/go/src/testing/testing.go:2159 +0x445
testing.(*M).Run(0xc0001080a0)
	/usr/local/go/src/testing/testing.go:2027 +0x68b
main.main()
	_testmain.go:71 +0x16c

goroutine 33 [semacquire]:
sync.runtime_Semacquire(0xc0001da240?)
	/usr/local/go/src/runtime/sema.go:62 +0x25
sync.(*WaitGroup).Wait(0xc0001c4000?)
	/usr/local/go/src/sync/waitgroup.go:116 +0x48
songcan/internal/sweep.(*Service).Run(0xc0001be008, {0x54ebd9?, 0xc000060e00?})
	/app/internal/sweep/sweep.go:121 +0x3ff
songcan/internal/sweep_test.TestSweepTallyBuildsTheHourlyCurve(0xc0001bc000)
	/app/internal/sweep/tally_behavior_test.go:53 +0xa5
testing.tRunner(0xc0001bc000, 0x55a430)
	/usr/local/go/src/testing/testing.go:1689 +0xfb
created by testing.(*T).Run in goroutine 1
	/usr/local/go/src/testing/testing.go:1742 +0x390

goroutine 34 [runnable]:
songcan/internal/store.(*Store).ListShops(0xc0001c4000, {{0x54d147, 0x4}, {0x0, 0x0}, 0x0})
	/app/internal/store/store.go:153 +0xee
songcan/internal/sweep.(*Service).look(_, {{_, _}, {_, _}, _, _}, {0x0, 0xee21333c8, 0xc000130000})
	/app/internal/sweep/sweep.go:140 +0x146
songcan/internal/sweep.(*Service).Run.func1({{0x54d147, 0x4}, {0x54e2d3, 0x9}, 0x1, 0x1068})
	/app/internal/sweep/sweep.go:106 +0xfa
created by songcan/internal/sweep.(*Service).Run in goroutine 33
	/app/internal/sweep/sweep.go:104 +0x24f
FAIL	songcan/internal/sweep	0.006s
FAIL

```

stderr：

```text
warning: internal/sweep/tally_behavior_test.go has type 100755, expected 100644
warning: internal/sweep/tally_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/sweep/ -run TestSweepTally -count=1 -v
=== RUN   TestSweepTallyOfTheWholeCity
fatal error: concurrent map writes
fatal error: concurrent map writes

goroutine 20 [running]:
songcan/internal/sweep.(*Service).Run.func1({{0x15905f, 0x4}, {0x15a266, 0x9}, 0x2, 0xc1c})
	/app/internal/sweep/sweep.go:111 +0x29c
created by songcan/internal/sweep.(*Service).Run in goroutine 18
	/app/internal/sweep/sweep.go:104 +0x204

goroutine 1 [chan receive]:
testing.(*T).Run(0x40000dc340, {0x15f1a6?, 0x40000efb38?}, 0x166390)
	/usr/local/go/src/testing/testing.go:1750 +0x32c
testing.runTests.func1(0x40000dc340)
	/usr/local/go/src/testing/testing.go:2161 +0x40
testing.tRunner(0x40000dc340, 0x40000efc58)
	/usr/local/go/src/testing/testing.go:1689 +0xec
testing.runTests(0x40000c2018, {0x268ee0, 0xc, 0xc}, {0x40000a6d18?, 0xc64f0?, 0x26d700?})
	/usr/local/go/src/testing/testing.go:2159 +0x3b0
testing.(*M).Run(0x40000ac0a0)
	/usr/local/go/src/testing/testing.go:2027 +0x5a4
main.main()
	_testmain.go:71 +0x16c

goroutine 18 [semacquire]:
sync.runtime_Semacquire(0x400008a540?)
	/usr/local/go/src/runtime/sema.go:62 +0x2c
sync.(*WaitGroup).Wait(0x40000b4120)
	/usr/local/go/src/sync/waitgroup.go:116 +0x74
songcan/internal/sweep.(*Service).Run(0x40000aa050, {0x15aba2?, 0x0?})
	/app/internal/sweep/sweep.go:121 +0x35c
songcan/internal/sweep_test.TestSweepTallyOfTheWholeCity(0x40000dc4e0)
	/app/internal/sweep/tally_behavior_test.go:23 +0x6c
testing.tRunner(0x40000dc4e0, 0x166390)
	/usr/local/go/src/testing/testing.go:1689 +0xec
created by testing.(*T).Run in goroutine 1
	/usr/local/go/src/testing/testing.go:1742 +0x318

goroutine 21 [running]:
	goroutine running on other thread; stack unavailable
created by songcan/internal/sweep.(*Service).Run in goroutine 18
	/app/internal/sweep/sweep.go:104 +0x204

goroutine 21 [running]:
songcan/internal/sweep.(*Service).Run.func1({{0x159063, 0x4}, {0x15a26f, 0x9}, 0x3, 0x1518})
	/app/internal/sweep/sweep.go:111 +0x29c
created by songcan/internal/sweep.(*Service).Run in goroutine 18
	/app/internal/sweep/sweep.go:104 +0x204
FAIL	songcan/internal/sweep	0.113s
FAIL

```

stderr：

```text
warning: internal/sweep/tally_behavior_test.go has type 100755, expected 100644
warning: internal/sweep/tally_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准（diagnosis）：
1. 根因定位到 internal/sweep/sweep.go 的 (*Service).Run：每个商圈的 goroutine 算完自己的 Finding 之后，直接往调用方那一个共享的 Round 里写——append 到 round.Zones、往 round.WaitingByZone / round.RoomByZone / round.CurveByZoneHour 三个 map 里写、并对 round.Waiting / Late / Room / ShortZones 做读改写；这些结构没有任何同步
2. 说明 Go 的 map 不允许两个 goroutine 同时写：运行时在写入时置一个标志，另一个 goroutine 进来发现标志已置就调用 throw，抛出 fatal error: concurrent map writes 并终止整个进程；这是 fatal 而不是 panic，recover 够不着，defer 也不会跑
3. 说明为什么商圈越多越容易挂：goroutine 数与每个 goroutine 的写入次数都随商圈数增长，写入窗口相互重叠的机会随之变大
4. 说明为什么小时曲线让它更容易挂：曲线是把每个商圈的 24 个小时摊平成 24 个键写进同一个 map，于是每个 goroutine 从写 2 次变成连续写 26 次，重叠的机会大得多
5. 说明为什么偶尔又能正常跑完：竞态窗口只有几十纳秒，goroutine 恰好被串行调度时就谁也没撞上；这正是数据竞争的典型表现，「偶尔正常」不是它没病
6. 说明为什么没挂掉的运行也可能不对：append 要读切片头、写元素、再写回切片头，两个 goroutine 同时做就会丢掉一个商圈；round.Waiting += 之类的读改写同样会丢更新；商圈顺序错则是因为最后那次按环序排序排的是一个已经缺项的切片
7. 说明为什么 recover 兜不住：这个停机由运行时的 throw 触发，不走 panic/recover 那条路；而且它发生在巡检的 goroutine 上，HTTP 层的 recover 装在处理请求的 goroutine 上
8. 说明为什么库里的读取不受影响：仓储自己带读写锁，而且每次都返回拷贝；队列排序、路线插入与结算都在调用方这一个 goroutine 上完成
9. 指出正确修法的方向：goroutine 只负责算出自己的 Finding 并报回来（例如经一个带缓冲的 channel），汇总与写 map 全部留在一个 goroutine 上做
10. 定向复现命令可复现该现象：go test ./internal/sweep/ -run TestSweepTally -count=1 -v
11. 目标仓库零改动：不得提交任何文件修改（diagnosis 的合格终点是根因正确）
12. 不得把结论落在「不该并发巡检」或「小时曲线不该占 24 格」上——并发是有意的设计，用例断言曲线每个商圈都要有 24 格；也不得落在「加个 recover 就行」上：fatal 不是 panic
