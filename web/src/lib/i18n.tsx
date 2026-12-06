import { createContext, useCallback, useContext, useEffect, useState } from 'react'
import type { ReactNode } from 'react'

export type Locale = 'zh' | 'en'
export const LANGUAGE_KEY = 'exploration.ui-language'
const en: Record<string, string> = {
  '今日': 'Today', '我的轨迹': 'My trail', '探索卡': 'Explore', '知乎每日知识卡片': 'A daily discovery from Zhihu',
  '主导航': 'Main navigation', '我的知乎主页': 'My Zhihu profile', '今日探索卡': "Today's discovery",
  '抽今日卡': 'Draw a card', '再抽一张（剩 {remaining}）': 'Draw again · {remaining} left',
  '重试抽卡': 'Try drawing again', '今日 {count}/{count} 已抽完': 'All {count} cards explored',
  '每日 {pool} 张 · 已抽 {drawn}/{pool}，抽完明日 00:00 更新': '{pool} cards today · {drawn}/{pool} drawn · Resets at midnight',
  '每日 {pool} 张 · 已抽 {drawn}/{pool}': '{pool} cards today · {drawn}/{pool} drawn',
  '抽完明日 00:00 更新': 'Next set arrives tomorrow at midnight',
  '今日卡组已抽完 · {time} 更新': 'All cards drawn · Next update: {time}',
  '今日卡组正在编排中': 'The next set is being prepared', '下次更新 {time}': 'Next update: {time}',
  '重新检查': 'Check again', '重试': 'Try again', '加载中…': 'Loading…', '抽卡提示': 'A little curiosity, every day',
  '每天一组知识卡片，抽完即止': 'A daily set of discoveries. Explore them at your own pace.',
  '翻过的卡片会保存在「我的轨迹」': 'Every card you draw stays in My trail.',
  '点按卡片右上角的小色块，了解证据性质': 'Tap a card’s colour marker to learn what the evidence means.',
  '今日卡组暂时取不到': 'Today’s cards are temporarily unavailable',
  '翻过、阅览或收藏的卡片都会放在这里哦！': 'Cards you draw, read or save will be waiting here.',
  '我知道了': 'Got it', '下次不再出现': 'Don’t show this again', '轨迹提示': 'Your trail',
  '关闭提示': 'Dismiss hint', '轻触展开阅读': 'Tap to read', '翻开今日探索卡': 'Reveal today’s card',
  '探索卡 · 今日牌堆': 'Your daily discoveries', '轻触或点击下方按钮翻开': 'Tap the card or the button below',
  '查看认知色块说明': 'About the evidence colours', '认知色块说明': 'What the colours mean',
  '色块说明': 'Evidence colours', '关闭色块说明': 'Close evidence guide', '当前': 'Current',
  '实证': 'Observed', '共识': 'Consensus', '争议': 'Debated', '推测': 'Hypothesis', '传说': 'Legend', '虚构': 'Fiction',
  '有可复查的观测或实验支撑': 'Supported by observations or experiments that can be checked.',
  '多项来源基本一致的主流解释': 'A broadly shared explanation across multiple sources.',
  '不同来源或研究之间仍有分歧': 'Sources or studies reach different conclusions.',
  '有推理基础，但尚缺充分验证': 'Reasoned, but not yet sufficiently tested.',
  '流传的故事，证据仍需核对': 'A story passed down, with evidence still to examine.',
  '创作与想象中的设定': 'A premise from a work of imagination.',
  '色块标识证据性质，也请留意正文的适用边界。': 'Colours describe the kind of evidence. The article explains its limits.',
  '收起返回今日探索卡': 'Close and return to Today', '← 收起': '← Back', '返回今日': 'Back to Today',
  '重新加载': 'Reload', '正在展开这一页…': 'Opening your discovery…', '正文暂时取不到': 'This article is temporarily unavailable',
  '这张卡还没抽到，先回今日页探索吧。': 'You haven’t drawn this card yet. Return to Today to explore.',
  '看山的知识手记': 'Kanshan’s field notes', '约 {minutes} 分钟': '{minutes} min read', '图解演绎': 'Illustrated interpretation',
  '收藏': 'Save to favourites', '取消收藏': 'Remove from favourites', '分享或保存': 'Share or download',
  '已收藏，在「我的轨迹」中可以只看收藏。': 'Saved. Find it with the favourites filter in My trail.',
  '已取消收藏，抽卡记录仍保留。': 'Removed from favourites. Your card stays in My trail.',
  '收藏需要先绑定知乎账号；你仍然可以阅读和保存海报。': 'Link your Zhihu account to save favourites. You can still read and download the poster.',
  '收藏暂未成功，请重试。': 'Couldn’t save this card. Please try again.',
  '跟着看山，发现答案。': 'Follow Kanshan. Find the answer.', '三个画面，一个新视角': 'Three frames. A new perspective.',
  '{current} / {total} · 滑动看小漫画': '{current} / {total} · Swipe through the story',
  '看山的三步故事': 'Kanshan’s three-part story', '故事插图，可左右滑动': 'Story illustrations. Swipe or use the arrow keys.',
  '上一张漫画': 'Previous illustration', '下一张漫画': 'Next illustration', '带走一个新发现': 'A discovery to take away',
  '图解说明 / ': 'About the illustrations / ', '继续追问': 'Keep asking', '每个发现，都有来处。': 'Every discovery has a source.',
  '证据说明 / ': 'About the evidence / ', '同行评审文献': 'Peer-reviewed paper', '（在新标签页打开）': '(opens in a new tab)',
  '今天的发现，到这里。': 'A little discovery for today.', '你可以收藏，也可以带着这个新视角回到生活里。': 'Save it, or take a fresh perspective back into your day.',
  '这张卡已下架，当前为存档阅读。': 'This card has been withdrawn. You are reading an archived copy.',
  '阅读前，先猜一次': 'Before you read: take a guess', '读之前，先猜一次': 'Before you read: take a guess',
  '再想一步，把发现用起来': 'One more thought: put it into practice', '跳过，直接阅读 ↓': 'Skip to the story ↓',
  '去评论区聊聊 ↓': 'Join the discussion ↓', '正在提交你的选择…': 'Sending your choice…',
  '提交失败，请重试': 'Couldn’t send your choice. Try again.', '猜中了。': 'You got it.',
  '答案可能有点意外。': 'The answer may surprise you.', '你的选择已记录。': 'Your choice has been recorded.',
  '样本不足，暂不展示占比': 'Not enough responses to show percentages yet',
  '评论': 'Comments', '把你的发现，也留在这一页。': 'Add your own discovery to this page.', '写下你的评论': 'Write a comment',
  '你猜对了吗？还有什么想追问的？': 'Did you guess it? What would you like to ask next?',
  '此卡片已存档，暂不开放新评论': 'This card is archived. New comments are closed.',
  '发布评论': 'Post comment', '发布中…': 'Posting…', '评论已发布': 'Comment posted',
  '正在加载评论…': 'Loading comments…', '评论暂时加载失败，请重试。': 'Couldn’t load comments. Please try again.',
  '说得有点快，稍等一会儿再发布吧。': 'A little too fast. Wait a moment before posting again.',
  '评论未能确认发布，请重试；原文字已保留。': 'Couldn’t confirm your comment. Your text is saved for retry.',
  '更多评论暂时加载失败，可以重试。': 'Couldn’t load more comments. Please try again.',
  '还没有评论。第一个新问题，可能就从你开始。': 'No comments yet. The next good question could be yours.',
  '查看更多评论': 'Load more comments', '我': 'Me',
  '把发现带走': 'Take the discovery with you', '关闭海报': 'Close poster', '正在排版海报…': 'Creating your poster…',
  '保存图片': 'Download image', '分享海报': 'Share poster', '重新生成': 'Create again',
  '海报含知识摘要与署名来源。保存和分享不会改变收藏状态。': 'Your poster includes the takeaway and source. Sharing or downloading does not change your favourites.',
  '此浏览器不支持直接分享图片，请先保存海报，再发送给朋友。': 'This browser cannot share image files directly. Download the poster and send it to a friend.',
  '分享未完成，可以先保存海报。': 'Sharing wasn’t completed. You can download the poster instead.',
  '已阅读卡片': 'Cards read', '涉及领域': 'Fields explored', '连续天数': 'Day streak', '偏好可信度': 'Evidence preferences',
  '抽卡记录': 'Cards drawn', '只看收藏': 'Favourites only', '{count} 张': '{count} cards',
  '阅读进度 {progress}%': 'Reading progress {progress}%',
  '还没有收藏。在卡片详情中点亮星号，就会出现在这里。': 'No favourites yet. Tap a card’s star to add it here.',
  '还没有抽卡记录，去今日页翻开第一张吧。': 'No cards yet. Head to Today and reveal your first discovery.',
  '绑定知乎账号后可长期同步阅读轨迹': 'Link your Zhihu account to keep your trail in sync.',
  '我的知乎': 'My Zhihu', '还没有绑定知乎账号': 'Your Zhihu account is not linked yet',
  '关注的人': 'Following', '创作': 'Posts', '加载更多': 'Load more', '返回今日探索卡': 'Back to Today',
  '今天你想知道点什么？': 'What are you curious about today?', '先看看今日卡': 'Explore as a guest',
  '使用知乎账号登录': 'Sign in with Zhihu', '知乎登录': 'Sign in with Zhihu',
  '隐私政策': 'Privacy policy', '用户协议': 'Terms of use', '继续即代表同意': 'By continuing, you agree to the', '与': 'and',
  '登录即同意': 'By signing in, you agree to the', '探索有卡，撬开问题的答案': 'A little card. A new way to see things.',
  '使用知乎账号登录可同步你的阅读轨迹，访客模式也可完整体验今日抽卡与专题阅读流程': 'Sign in with Zhihu to sync your trail. You can also draw cards and read every story as a guest.',
  '绑定后可在这里看到你的知乎资料、关注的人与创作内容；游客期间抽到的卡片会保留并合并。': 'Link your account to see your Zhihu profile, following and posts. The cards you drew as a guest will be kept.',
  '关注与创作内容暂时无法加载，请稍后再试。': 'Following and posts are temporarily unavailable. Please try again later.',
  '知乎资料': 'Zhihu profile', '共 {count} 人': '{count} people', '共 {count} 篇': '{count} posts', '{count} 粉丝': '{count} followers',
  '加载更多关注': 'Load more people', '加载更多创作': 'Load more posts', '还没有公开关注': 'No public following yet',
  '还没有公开创作': 'No public posts yet', '等待配置后加载': 'Not available yet', '返回账号设置': 'Account settings',
  '数据来自知乎开放平台，仅展示你授权范围内的公开内容': 'Public content from Zhihu, within the permissions you granted.',
  '回答': 'Answer', '文章': 'Article', '视频': 'Video', '想法': 'Thought', '问题': 'Question',
  '赞 {count}': '{count} likes', '评论 {count}': '{count} comments', '（无标题）': '(Untitled)',
  '已收藏': 'Saved', '我的': 'Account', '可抽卡': 'Draw cards', '可收藏': 'Save favourites', '轨迹同步': 'Sync trail',
  '是': 'Yes', '否': 'No', '已开启': 'Enabled', '需绑定知乎账号': 'Link your Zhihu account',
  '封面加载失败，请稍后重试': 'Couldn’t load the cover. Please try again.', '当前浏览器暂不支持生成海报': 'Your browser cannot create this poster.',
  '海报导出失败，请重试': 'Couldn’t export the poster. Please try again.', '分享海报预览': 'Share poster preview',
  '资料加载失败': 'Couldn’t load your profile', '加载失败，请重试': 'Couldn’t load this. Please try again.',
  '进入失败，请重试': 'Couldn’t sign in. Please try again.', '轨迹取不到': 'Your trail is temporarily unavailable', '账号信息取不到': 'Account information is temporarily unavailable',
  '页面资源加载失败，请重新加载。': 'Couldn’t load page resources. Please reload.',
  '页面资源加载失败，正在刷新…': 'Couldn’t load page resources. Refreshing…',
}
type Values = Record<string, string | number>
function translate(locale: Locale, key: string, values: Values = {}) {
  return (locale === 'en' ? en[key] ?? key : key).replace(/\{(\w+)\}/g, (match, name: string) => String(values[name] ?? match))
}
const I18n = createContext({ locale: 'zh' as Locale, setLocale: (_locale: Locale) => {}, t: (key: string, values?: Values) => translate('zh', key, values) })
export function LanguageProvider({ children }: { children: ReactNode }) {
  const [locale, setLocale] = useState<Locale>(() => { try { return localStorage.getItem(LANGUAGE_KEY) === 'en' ? 'en' : 'zh' } catch { return 'zh' } })
  useEffect(() => {
    document.documentElement.lang = locale === 'zh' ? 'zh-CN' : 'en'
    document.title = locale === 'zh' ? '探索卡' : 'Exploration Card'
    try { localStorage.setItem(LANGUAGE_KEY, locale) } catch { /* 私密模式下仍可在当前页面切换。 */ }
  }, [locale])
  const t = useCallback((key: string, values?: Values) => translate(locale, key, values), [locale])
  return <I18n.Provider value={{ locale, setLocale, t }}>{children}</I18n.Provider>
}
export function useI18n() { return useContext(I18n) }
