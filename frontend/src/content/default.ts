import type { ContentTemplate } from '@/types/site-content'

export const siteTemplate: ContentTemplate = {
  siteInfo: {
    slug: '',
    seo: {
      title: '',
      description: 'ご予約はWEBから承ります。',
    },
  },
  sections: {
    hero: {},
    staff: {
      title: 'スタッフ紹介',
    },
    menu: {
      title: 'メニュー・料金',
    },
    reservation: {
      title: 'ご予約',
      body: 'ご希望の日時を選んでご予約ください。',
      web_text: 'WEB予約する',
    },
    access: {},
  },
  images: {
    images: [],
    before_after: [],
  },
}
