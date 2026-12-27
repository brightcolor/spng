import { linkClick } from '../router'
import { t } from '../i18n'
import { buttonClass } from '../ui/Button'
import { Empty } from '../ui/Controls'
import { Page, PageHeader } from '../ui/Page'

/** Shown for an address that leads nowhere: one that no page answers to, or a host that is gone. */
export function NotFound({ title, text }: { title: string; text: string }) {
  return (
    <Page>
      <PageHeader title={title} />
      <Empty title={text} body={t('Check the address for a typing mistake, or find the host or page with the search (Ctrl K).')}
        action={<a href="/" onClick={linkClick} class={buttonClass('outline')}>{t('To the overview')}</a>} />
    </Page>
  )
}
