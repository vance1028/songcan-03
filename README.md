# songcan - 外卖配送调度台账

`songcan` 是一个外卖配送调度台账的后端与命令行工具。城市按环路切成商圈;门店开在商圈里,
出餐要花时间;骑手一次带几单,沿着一串取送站点跑;订单在门店下单,取餐后送到某个商圈的地址。

调度台负责把待派订单排成队列、给订单挑骑手、把新单插进骑手的路线、并发巡检各商圈的运力、
结算骑手收入与平台抽成,并按商圈、门店、骑手、时段出报表。

命令行打印的账本与 HTTP API 提供的是同一份数据。

## 构建与运行

```sh
go build ./...
go vet ./...
go test ./...

go run ./cmd/songcan overview
go run ./cmd/songcan serve -addr 127.0.0.1:8820
```

## 子命令

| 子命令 | 作用 |
| --- | --- |
| `overview` | 一屏看完整个调度台 |
| `zones` | 商圈 |
| `shops` | 门店(`-zone` 可限定商圈) |
| `riders` | 骑手(`-zone` 可限定商圈) |
| `orders` | 订单台账(`-state` / `-zone` 可限定) |
| `queue` | 待派单队列 |
| `late` | 已超时的单 |
| `route` | 某个骑手的路线(`-rider`) |
| `city` | 各商圈运力巡检 |
| `hours` | 按小时汇总 |
| `cancelled` | 取消原因统计 |
| `assign` | 把一单派给骑手(`-order`,不给就派队头) |
| `sweep` | 按队列顺序连续派单(`-most`) |
| `settle` | 当日结算 |
| `sheets` | 骑手工资单 |
| `serve` | 启动 HTTP API(`-addr`) |
| `version` / `help` | 版本与帮助 |

## HTTP 路由

只读:

| 方法 | 路径 |
| --- | --- |
| GET | `/healthz` |
| GET | `/api/zones`、`/api/zones/{id}` |
| GET | `/api/shops`(`?zone_id=` `?state=` `?taking=1`)、`/api/shops/{id}` |
| GET | `/api/riders`(`?zone_id=` `?state=` `?on_duty=1` `?has_room=1`)、`/api/riders/{id}` |
| GET | `/api/riders/{id}/route` |
| GET | `/api/orders`(`?shop_id=` `?zone_id=` `?rider_id=` `?state=` `?open=1` `?waiting=1`)、`/api/orders/{id}` |
| GET | `/api/queue` |
| GET | `/api/report/overview` `zones` `shops` `riders` `hours` `late` `cancelled` `settle` `sheets` |

写入(需要 `X-Operator` 头):

| 方法 | 路径 | 作用 |
| --- | --- | --- |
| POST | `/api/orders` | 受理一单 |
| POST | `/api/orders/{id}/assign` | 把一单派给骑手 |
| POST | `/api/orders/{id}/pickup` | 标记已取餐 |
| POST | `/api/orders/{id}/deliver` | 标记已送达 |
| POST | `/api/orders/{id}/cancel` | 取消一单 |
| POST | `/api/sweep`(`?most=`) | 连续派单并巡检全城 |

缺少 `X-Operator` 头时返回 400 与 `NO_OPERATOR`。

```sh
curl -s localhost:8820/api/report/overview
curl -s localhost:8820/api/queue
curl -s localhost:8820/api/riders/R-03/route
curl -s -X POST localhost:8820/api/orders -H 'X-Operator: ops-1' \
  -H 'Content-Type: application/json' \
  -d '{"shop_id":"S-001","zone_id":"Z-02","food_fen":3000,"fee_fen":400}'
curl -s -X POST 'localhost:8820/api/sweep?most=3' -H 'X-Operator: ops-1'
```

## 包结构

| 包 | 职责 |
| --- | --- |
| `internal/errs` | 错误码、哨兵与 `Wrap`,以及按码归类的辅助函数 |
| `internal/model` | 商圈、门店、骑手、订单、站点等领域类型与时刻工具 |
| `internal/store` | 内存仓储,按标识符排序返回,读写都是拷贝 |
| `internal/queue` | 把待派订单排成派单队列 |
| `internal/route` | 骑手路线的插入、删除与里程 |
| `internal/dispatch` | 受理、挑骑手、派单、取餐、送达、取消 |
| `internal/sweep` | 并发巡检各商圈的运力 |
| `internal/settle` | 结算骑手收入与平台抽成 |
| `internal/report` | 汇总成总览与各类报表 |
| `internal/api` | HTTP 路由与视图 |
| `internal/seed` | 演示数据集 |
| `cmd/songcan` | 命令行与 `serve` 入口 |

## 演示数据集

`internal/seed` 载入 2026-08-16 12:30 午高峰这一刻的账本:5 个商圈 Z-01..Z-05(环序 1、2、3、4、8,
所以 Z-05 离其他商圈很远);9 家门店(8 家在营业,S-007 已休息,S-003 与 S-006 出餐慢;
**S-009「临时档口」当初录入时没填出餐时长**);6 名骑手(在岗 4 名,R-03 已满载、R-05 已下线、
R-06 休息中,在岗骑手合计还能接 13 单);18 单(已送达 5、已取餐 1、已派单 2、待派 6、已取消 4),
餐费合计 671.00 元、配送费 75.00 元,在途超时 3 单、送达超时 2 单。

待派的 6 单里有两单(O-0012、O-0014)是**客户主动要求晚点送**的预约单,而且它们下单最早:
O-0014 在 10:50、O-0012 在 11:05,都早于任何一单已超时的。

4 单取消里有两单是同一个原因(`SHOP_CLOSED`),另外两单各是 `OUT_OF_RANGE` 与 `RIDER_OFFLINE`。

## 容器

```sh
docker build --platform linux/amd64 --target verify -t songcan-verify .
docker build --platform linux/amd64 --target runtime -t songcan .
docker run --rm songcan overview
docker run --rm -p 8820:8820 songcan serve -addr 0.0.0.0:8820
```

`verify` 阶段跑 `gofmt` 检查、`go vet ./...` 与 `go test ./...`;`runtime` 阶段是一个
`scratch` 镜像,只有静态链接的二进制,以非 root 身份运行。
