/** The content block from 1280 px: 920 px, centred, less only beside a side nav that larger text widens (DESIGN §2.1). */
export const PAGE_BLOCK = 'w-full xl:mx-auto xl:w-[920px] xl:max-w-full';
/** Its two columns, 448 + 24 + 448 px. */
export const PAGE_COLUMNS =
	'xl:grid xl:grid-cols-[repeat(2,minmax(0,448px))] xl:items-start xl:gap-x-[24px]';
/** A column: from 1280 px a stack with the gap of the block, below it nothing, so its children stand in the block. */
export const PAGE_COLUMN = 'contents gap-y-[inherit] xl:flex xl:min-w-0 xl:flex-col';
