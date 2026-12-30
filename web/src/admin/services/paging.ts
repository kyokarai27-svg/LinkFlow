/**
 * 列表加载完之后校正越界页码。
 *
 * 典型场景:停在最后一页,把这页仅剩的几条删完 —— total 变小了但 currentPage 没动,
 * 下一次请求的 offset 直接落到结果集之外,表格空白,而分页器里已经没有那一页可以点回去。
 * 换筛选条件导致结果集骤减也是同一回事。
 *
 * @returns 需要跳转到的页码;当前页码合法时返回 null。
 */
export function overflowPage(total: number, pageSize: number, current: number): number | null {
  if (pageSize <= 0) return null
  if (total <= 0) return current > 1 ? 1 : null
  const last = Math.ceil(total / pageSize)
  return current > last ? last : null
}
