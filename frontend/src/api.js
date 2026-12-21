import {
  AddProduct,
  CollectAll,
  CollectProduct,
  GetActivity,
  GetCollectionStatus,
  GetProduct,
  GetProductImage,
  GetSamples,
  GetSettings,
  ImportCookies,
  ListProducts,
  RecordPrice,
  RemoveProduct,
  SaveSettings,
} from '../wailsjs/go/app/App'
import { BrowserOpenURL, EventsOn } from '../wailsjs/runtime/runtime'

export { BrowserOpenURL, EventsOn }

export const api = {
  listProducts: ListProducts,
  getProduct: GetProduct,
  getProductImage: GetProductImage,
  addProduct: AddProduct,
  removeProduct: RemoveProduct,
  collectProduct: CollectProduct,
  collectAll: CollectAll,
  getSamples: GetSamples,
  recordPrice: RecordPrice,
  getSettings: GetSettings,
  saveSettings: SaveSettings,
  importCookies: ImportCookies,
  getCollectionStatus: GetCollectionStatus,
  getActivity: GetActivity,
}

export function errorText(error) {
  if (!error) return 'Неизвестная ошибка.'
  if (typeof error === 'string') return error
  return error.message || String(error)
}
