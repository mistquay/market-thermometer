// 类型层面的测试（由 CI 的 Typecheck 步骤执行，不产生运行时逻辑）：
// 遍历 api 的全部接口，凡是 Promise 解析为数组（含 数组 | null）的，都必须来自 requestList（返回 ApiListPromise），
// 保证后端返回 null 时前端拿到 []，而不是让页面在 null.map 上崩溃。
// 失败时 tsc 会报出绕过 requestList 的接口名。运行时行为见 endpoints.test.mjs。
import type { ApiListPromise, api } from './endpoints'

type Api = typeof api
type Returned<K extends keyof Api> = Api[K] extends (...args: never[]) => infer R ? R : never
type ArrayEndpoint = { [K in keyof Api]: NonNullable<Awaited<Returned<K>>> extends readonly unknown[] ? K : never }[keyof Api]
type BypassesRequestList = { [K in ArrayEndpoint]: Returned<K> extends ApiListPromise<unknown> ? never : K }[ArrayEndpoint]

// 有接口绕过 requestList 时，这里的类型会变成该接口名，赋值 true 即报错。
export const everyListEndpointUsesRequestList: [BypassesRequestList] extends [never] ? true : BypassesRequestList = true
// 确认遍历本身有效：已知的列表接口确实被识别为数组接口。
export const listEndpointsAreDetected: 'priceAlerts' extends ArrayEndpoint ? ('compositeAlerts' extends ArrayEndpoint ? true : false) : false = true
