import type { DrawnCard } from '../api/types'
import { illustrationPath } from '../lib/editorial'
import { CARD_FACE_COVER_SIZES, coverSrcSet } from '../lib/cover'
import { useI18n } from '../lib/i18n'

/** 已解锁的卡面先于正文出现，同一封面候选图沿用抽卡页面的缓存。 */
export function ReadingCoverPreview({ card }: { card: DrawnCard }) {
  const { t } = useI18n()
  const editorial = card.editorial
  const image = illustrationPath(editorial?.cover)
  return <article className="editorial-article" aria-busy="true">
    <section className={`editorial-hero ${image ? '' : 'editorial-hero-text'}`}>
      <div className="editorial-heading">
        <p className="editorial-kicker">{editorial?.eyebrow ?? card.cardNoLabel}</p>
        <h1>{editorial?.shortTitle ?? card.title}</h1>
        {editorial?.hook && <p className="editorial-deck">{editorial.hook}</p>}
      </div>
      {image && <figure className="editorial-cover">
        <img src={image} srcSet={coverSrcSet(image)} sizes={CARD_FACE_COVER_SIZES} width="941" height="1672"
          alt={editorial?.coverAlt ?? card.title} {...{ fetchpriority: 'high' }} />
      </figure>}
      <span className="sr-only" role="status">{t('正在展开这一页…')}</span>
    </section>
  </article>
}
